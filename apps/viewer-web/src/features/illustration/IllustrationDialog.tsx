import { AiSendConfirmation } from "../ai-generation/AiSendConfirmation";
import { useContext, useEffect, useRef, useState } from "react";
import { ReaderPanelWorkspaceContext } from "../reader/readerPanelWorkspace";
import { ReaderFloatingPanel } from "../../ReaderFloatingPanel";
import { useDialogBackdropDismiss } from "../../hooks/useDialogBackdropDismiss";
import { memoAssetUrl } from "../memos/api";
import { notifyEpisodeIllustrationChanged } from "../memos/illustrationEvents";
import { generateIllustration, type Illustration, type IllustrationPlan, type IllustrationStyle, illustrationStyles, prepareIllustration } from "./api";

export function IllustrationDialog({
  episodeIndex,
  novelId,
  onClose,
  illustrations
}: {
  episodeIndex: string;
  novelId: string;
  onClose: () => void;
  illustrations: Illustration[];
}) {
  const inReaderWorkspace = useContext(ReaderPanelWorkspaceContext) !== null;
  const dialogRef = useRef<HTMLDialogElement>(null);
  const pending = useRef<AbortController | null>(null);
  const [plan, setPlan] = useState<IllustrationPlan | null>(null);
  const [style, setStyle] = useState<IllustrationStyle>("light_novel");
  const [busy, setBusy] = useState<"plan" | "image" | null>(null);
  const [error, setError] = useState("");
  const [generated, setGenerated] = useState<Illustration | null>(null);
  const [previewId, setPreviewId] = useState<string | null>(null);
  const backdropEvents = useDialogBackdropDismiss(close);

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
        const saved = await generateIllustration(novelId, episodeIndex, plan, style, controller.signal);
        if (!controller.signal.aborted) {
          setGenerated(saved);
          setPreviewId(saved.memoId);
          setPlan(null);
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

  const items = generated && !illustrations.some((item) => item.memoId === generated.memoId)
    ? [...illustrations, generated]
    : illustrations;
  const preview = items.find((item) => item.memoId === previewId) ?? items[0];
  const planNotice = "場面の提案には現在話と直前最大2話を使います。人物を描く場合は、容姿の手がかりとして、人物一覧にある容姿と、検索した以前の話の抜粋も AI 生成設定の送信先に送ることがあります。";

  function close() {
    if (!pending.current) onClose();
  }

  return (
    <dialog
      aria-label="AI挿絵"
      className={`memo-dialog illustration-dialog${inReaderWorkspace ? " reader-panel-native" : ""}`}
      data-reader-panel-interactive
      {...backdropEvents}
      onCancel={(event) => { event.preventDefault(); close(); }}
      ref={dialogRef}
    >
      <ReaderFloatingPanel className="reader-overlay-panel--memo" onBeforeBack={() => !pending.current} onClose={busy ? undefined : close} role="region" title="AI挿絵">
        <p className="reader-spoiler-boundary">挿絵にはこの話の後半の内容が含まれることがあります。</p>
        {error && (!preview || plan) ? <p role="alert">{error}</p> : null}
        {busy ? (
          <p className="reader-panel-progress" role="status">
            <span aria-hidden="true" className="reader-panel-spinner" />
            {busy === "plan" ? "挿絵案を作成中…" : "画像を生成中…"}
          </p>
        ) : null}
        {preview && !plan ? (
          <>
            <div className="reader-panel-card illustration-result">
              <img alt="この話のAI挿絵" src={memoAssetUrl(novelId, preview.assetId)} />
              {preview.scene ? <p>{preview.scene}</p> : null}
              {generated ? <p role="status">作品メモに保存し、話のタイトル直後に追加しました。</p> : null}
            </div>
            {items.length > 1 ? (
              <fieldset className="reader-actions illustration-thumbnails">
                <legend>保存した場面</legend>
                {items.map((item, index) => (
                  <button
                    aria-pressed={item.memoId === preview.memoId}
                    key={item.memoId}
                    onClick={() => setPreviewId(item.memoId)}
                    type="button"
                  >
                    <img alt="" loading="lazy" src={memoAssetUrl(novelId, item.assetId)} />
                    <span>{item.scene || `挿絵 ${index + 1}`}</span>
                  </button>
                ))}
              </fieldset>
            ) : null}
            {busy ? null : (
              <>
                <p>{planNotice}</p>
                <p>作成済みの場面名も送って、別の場面を探します。テキスト生成にも料金がかかる場合があります。削除は作品メモから行えます。</p>
                {error ? <p role="alert">{error}</p> : null}
                <div className="reader-actions">
                  <button onClick={() => void run("plan")} type="button">別の場面を描く</button>
                </div>
              </>
            )}
          </>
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
            <AiSendConfirmation
              sends={[{ content: "画風・構図・容姿の指定", destination: "OpenRouter" }]}
              models={[{ kind: "image", modelId: plan.imageModel }]}
              imageCount={1}
              note="容姿を空欄にすると指定しません。"
            />
            <div className="reader-actions">
              <button disabled={!!busy || !plan.prompt.trim()} onClick={() => void run("image")} type="button">画像を生成して保存</button>
              {preview ? <button disabled={!!busy} onClick={() => { setPlan(null); setError(""); }} type="button">保存した場面へ戻る</button> : null}
            </div>
          </>
        ) : (
          <>
            <p>{planNotice}</p>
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
