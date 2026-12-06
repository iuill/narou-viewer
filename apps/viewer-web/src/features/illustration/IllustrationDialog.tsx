import { useEffect, useRef, useState } from "react";
import { ReaderFloatingPanel } from "../../ReaderFloatingPanel";
import { memoAssetUrl } from "../memos/api";
import { notifyEpisodeIllustrationChanged } from "../memos/illustrationEvents";
import { generateIllustration, type IllustrationPlan, type IllustrationStyle, illustrationStyles, prepareIllustration } from "./api";

export function IllustrationDialog({
  episodeIndex,
  novelId,
  onClose,
  savedImageUrl
}: {
  episodeIndex: string;
  novelId: string;
  onClose: () => void;
  savedImageUrl: string | null;
}) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const pending = useRef<AbortController | null>(null);
  const [plan, setPlan] = useState<IllustrationPlan | null>(null);
  const [style, setStyle] = useState<IllustrationStyle>("light_novel");
  const [busy, setBusy] = useState<"plan" | "image" | null>(null);
  const [error, setError] = useState("");
  const [assetId, setAssetId] = useState("");

  useEffect(() => {
    const dialog = dialogRef.current;
    dialog?.showModal();
    return () => {
      pending.current?.abort();
      dialog?.close();
    };
  }, []);

  async function run(stage: "plan" | "image") {
    if (pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(stage);
    setError("");
    try {
      if (stage === "plan") {
        const result = await prepareIllustration(novelId, episodeIndex, controller.signal);
        if (!controller.signal.aborted) setPlan(result);
      } else if (plan) {
        const { assetId } = await generateIllustration(novelId, episodeIndex, plan, style, controller.signal);
        if (!controller.signal.aborted) {
          setAssetId(assetId);
          notifyEpisodeIllustrationChanged();
        }
      }
    } catch (failure) {
      if (!controller.signal.aborted) setError(failure instanceof Error ? failure.message : "処理に失敗しました。");
    } finally {
      if (!controller.signal.aborted) setBusy(null);
      pending.current = null;
    }
  }

  const imageUrl = assetId ? memoAssetUrl(novelId, assetId) : savedImageUrl;

  function close() {
    if (!pending.current) onClose();
  }

  return (
    <dialog
      aria-label="AI挿絵"
      className="memo-dialog illustration-dialog"
      data-reader-panel-interactive
      onCancel={(event) => { event.preventDefault(); close(); }}
      ref={dialogRef}
    >
      <ReaderFloatingPanel className="reader-overlay-panel--memo" onClose={busy ? undefined : close} role="region" title="AI挿絵">
        {error ? <p role="alert">{error}</p> : null}
        {busy ? <p role="status">{busy === "plan" ? "挿絵案を作成中…" : "画像を生成中…"}</p> : null}
        {imageUrl ? (
          <div className="reader-panel-card illustration-result">
            <img alt="この話のAI挿絵" src={imageUrl} />
            <p role={assetId ? "status" : undefined}>{assetId ? "作品メモに保存し、話のタイトル直後に追加しました。" : "作品メモに保存済みです。作り直すには作品メモから削除してください。"}</p>
          </div>
        ) : plan ? (
          <>
            <div className="reader-panel-card memo-editor">
              <strong>選ばれた場面</strong>
              <p>{plan.scene}</p>
              <label>
                画風
                <select disabled={!!busy} onChange={(event) => setStyle(event.target.value as IllustrationStyle)} value={style}>
                  {Object.entries(illustrationStyles).map(([id, label]) => <option key={id} value={id}>{label}</option>)}
                </select>
              </label>
              <label className="memo-editor">
                構図・雰囲気
                <textarea
                  disabled={!!busy}
                  maxLength={2000}
                  onChange={(event) => setPlan({ ...plan, prompt: event.target.value })}
                  rows={4}
                  value={plan.prompt}
                />
              </label>
            </div>
            {plan.characters.map((character, index) => (
              <div className="reader-panel-card memo-editor" key={character.name}>
                {character.profileAppearance ? <p>人物一覧の容姿（参考）「{character.profileAppearance}」</p> : null}
                {character.evidence ? <p>{`本文の描写（${character.evidenceEpisodeNumber ? `第${character.evidenceEpisodeNumber}話・` : ""}参考）「${character.evidence}」`}</p> : !character.profileAppearance ? <p>参照した本文では、容姿の根拠を確認できませんでした。</p> : null}
                <label className="memo-editor">
                  {character.name}の容姿（AIの案・編集可）
                  <textarea
                    disabled={!!busy}
                    maxLength={300}
                    onChange={(event) => {
                      const appearance = event.target.value;
                      setPlan({ ...plan, characters: plan.characters.map((item, i) => i === index ? { ...item, appearance } : item) });
                    }}
                    rows={2}
                    value={character.appearance}
                  />
                </label>
              </div>
            ))}
            <p>容姿を空欄にすると指定しません。画風・構図・容姿の指定を OpenRouter に送り、画像を1枚生成します。料金がかかる場合があります。</p>
            <div className="reader-actions">
              <button disabled={!!busy || !plan.prompt.trim()} onClick={() => void run("image")} type="button">画像を生成して保存</button>
            </div>
          </>
        ) : (
          <>
            <p>場面の提案には現在話と直前最大2話を使います。人物を描く場合は、容姿の手がかりとして、人物一覧にある容姿と、検索した以前の話の抜粋も AI 生成設定の送信先に送ることがあります。挿絵には現在話の後半の内容が含まれることがあります。</p>
            <p>この操作では画像はまだ作りません。テキスト生成にも料金がかかる場合があります。</p>
            <div className="reader-actions">
              <button disabled={!!busy} onClick={() => void run("plan")} type="button">挿絵案を作る</button>
            </div>
          </>
        )}
      </ReaderFloatingPanel>
    </dialog>
  );
}
