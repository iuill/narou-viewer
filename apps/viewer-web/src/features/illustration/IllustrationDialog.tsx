import { AiSendConfirmation } from "../ai-generation/AiSendConfirmation";
import { useContext, useEffect, useRef, useState } from "react";
import { ReaderPanelWorkspaceContext } from "../reader/readerPanelWorkspace";
import { ReaderFloatingPanel } from "../../ReaderFloatingPanel";
import { useDialogBackdropDismiss } from "../../hooks/useDialogBackdropDismiss";
import { memoAssetUrl } from "../memos/api";
import { notifyEpisodeIllustrationChanged } from "../memos/illustrationEvents";
import { generateIllustration, getIllustrationRecap, type Illustration, type IllustrationPlan, type IllustrationStyle, illustrationStyles, prepareIllustration } from "./api";
import type { IllustrationTarget } from "./paragraph";

export function IllustrationDialog({
  sourceContentEtag,
  getTarget,
  episodeIndex,
  novelId,
  onClose,
  previousEpisodeFetched,
  previousEpisodeIndex,
  illustrations
}: {
  sourceContentEtag: string | undefined;
  getTarget: () => IllustrationTarget | null;
  episodeIndex: string;
  novelId: string;
  onClose: () => void;
  previousEpisodeFetched: boolean;
  previousEpisodeIndex: string | null;
  illustrations: Illustration[];
}) {
  const [target] = useState(getTarget);
  const inReaderWorkspace = useContext(ReaderPanelWorkspaceContext) !== null;
  const dialogRef = useRef<HTMLDialogElement>(null);
  const pending = useRef<AbortController | null>(null);
  const [mode, setMode] = useState<"current" | "recap">("current");
  const [plans, setPlans] = useState<Record<typeof mode, IllustrationPlan | null>>({ current: null, recap: null });
  const [savedRecap, setSavedRecap] = useState<Illustration | null>(null);
  const [recapLoaded, setRecapLoaded] = useState(false);
  const [recapLoadError, setRecapLoadError] = useState("");
  const recap = mode === "recap";
  const plan = plans[mode];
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

  useEffect(() => {
    if (!recap || recapLoaded || recapLoadError) return;
    const controller = new AbortController();
    void getIllustrationRecap(novelId, episodeIndex, controller.signal).then(
      (saved) => {
        if (controller.signal.aborted) return;
        setSavedRecap(saved);
        setRecapLoaded(true);
      },
      (failure: unknown) => {
        if (controller.signal.aborted) return;
        setRecapLoadError(failure instanceof Error ? failure.message : "前話の振り返りを取得できませんでした。");
      }
    );
    return () => controller.abort();
  }, [recap, recapLoaded, recapLoadError, novelId, episodeIndex]);

  function setPlan(next: IllustrationPlan | null) {
    setPlans((current) => ({ ...current, [mode]: next }));
  }

  function chooseMode(next: typeof mode) {
    if (pending.current || mode === next) return;
    setError("");
    setRecapLoadError("");
    setMode(next);
  }

  async function run(stage: "plan" | "image") {
    if (pending.current || (stage === "plan" && recap && !previousEpisodeFetched)) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(stage);
    setError("");
    try {
      if (stage === "plan") {
        const position = recap ? null : target?.position;
        if (position === undefined) return;
        const result = await prepareIllustration(novelId, episodeIndex, controller.signal, position);
        if (!controller.signal.aborted) setPlan(result);
      } else if (plan) {
        const saved = await generateIllustration(novelId, episodeIndex, plan, style, controller.signal, recap);
        if (!controller.signal.aborted) {
          if (recap) {
            setSavedRecap(saved);
          } else {
            setGenerated(saved);
            setPreviewId(saved.memoId);
            notifyEpisodeIllustrationChanged();
          }
          setPlan(null);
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
  const preview = recap ? savedRecap : items.find((item) => item.memoId === previewId) ?? items[0];
  const planNotice = recap ? "あらすじと挿絵案を作るため、前話の本文または抜粋だけを AI 生成設定の送信先に送ります。現在話の本文は送りません。" : "この段落までの本文と直前最大2話の抜粋を AI 生成設定の送信先に送ります。前話までの人物一覧の容姿や、以前の話の検索抜粋も送ることがあります。";

  function close() {
    if (!pending.current) onClose();
  }

  return (
    <dialog
      aria-label="AI挿絵"
      className={`overlay overlay--dialog memo-dialog illustration-dialog${inReaderWorkspace ? " reader-panel-native" : ""}`}
      data-reader-panel-interactive
      {...backdropEvents}
      onCancel={(event) => { event.preventDefault(); close(); }}
      ref={dialogRef}
    >
      <ReaderFloatingPanel className="reader-overlay-panel--memo" onBeforeBack={() => !pending.current} onClose={busy ? undefined : close} role="region" title="AI挿絵">
        {previousEpisodeIndex ? (
          <fieldset aria-label="AI挿絵の対象" className="reader-actions illustration-mode">
            <button aria-pressed={!recap} disabled={!!busy} onClick={() => chooseMode("current")} type="button">この話の挿絵</button>
            <button aria-pressed={recap} disabled={!!busy} onClick={() => chooseMode("recap")} type="button">前話を振り返る</button>
          </fieldset>
        ) : null}
        <p className="reader-spoiler-boundary">
          {recap ? "前話の内容だけを振り返ります。" : target
            ? "このページで最初に見える段落の末尾までを使い、その直後に挿絵を入れます。"
            : "本文の段落が見えるページで開くと、挿絵を作れます。"}
          {!recap && target?.continues ? <strong> この段落は次のページに続きます。続きも挿絵案に使います。</strong> : null}
        </p>
        {error && (!preview || plan) ? <p role="alert">{error}</p> : null}
        {busy ? (
          <p className="reader-panel-progress" role="status">
            <span aria-hidden="true" className="reader-panel-spinner" />
            {busy === "plan" ? (recap ? "前話の振り返りを作成中…" : "挿絵案を作成中…") : "画像を生成中…"}
          </p>
        ) : null}
        {recap && !recapLoaded ? (
          recapLoadError ? (
            <>
              <p role="alert">{recapLoadError}</p>
              <div className="reader-actions">
                <button onClick={() => setRecapLoadError("")} type="button">読み込み直す</button>
              </div>
            </>
          ) : <p role="status">前話の振り返りを読み込み中…</p>
        ) : preview && !plan ? (
          <>
            {recap ? <RecapSummary summary={preview.summary} /> : null}
            <div className="reader-panel-card illustration-result">
              <img alt={recap ? "前話のAI挿絵" : "この話のAI挿絵"} src={memoAssetUrl(novelId, preview.assetId)} />
              {preview.scene ? <p>{preview.scene}</p> : null}
              {!recap && preview.position && sourceContentEtag && preview.position.contentEtag !== sourceContentEtag ? (
                <p role="status">作成時と本文の版が異なるため、挿絵の位置が場面からずれている場合があります。</p>
              ) : !recap && generated?.memoId === preview.memoId ? <p role="status">作品メモに保存し、対象の段落の直後に追加しました。</p> : null}
            </div>
            {!recap && items.length > 1 ? (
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
            {recap ? <p>作品メモに保存済みです。削除は作品メモから行えます。</p> : null}
            {busy || recap || !target ? null : (
              <>
                <p>{planNotice}</p>
                <p>この段落までに保存した場面名も送って、別の場面を探します。テキスト生成にも料金がかかる場合があります。削除は作品メモから行えます。</p>
                {error ? <p role="alert">{error}</p> : null}
                <div className="reader-actions">
                  <button onClick={() => void run("plan")} type="button">別の場面を描く</button>
                </div>
              </>
            )}
          </>
        ) : plan ? (
          <>
            {recap ? <RecapSummary summary={plan.summary} /> : null}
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
              <button aria-busy={busy === "image"} className="btn btn--primary" disabled={!!busy || !plan.prompt.trim()} onClick={() => void run("image")} type="button">画像を生成して保存</button>
              {preview ? <button className="btn btn--tonal" disabled={!!busy} onClick={() => { setPlan(null); setError(""); }} type="button">保存した場面へ戻る</button> : null}
            </div>
          </>
        ) : (
          <>
            {recap && !previousEpisodeFetched ? (
              <p id="illustration-recap-body-unavailable">前話の本文が未取得です。取得後に振り返りを作れます。</p>
            ) : (
              <>
                {recap || target ? <p>{planNotice}</p> : null}
                <p>この操作では画像はまだ作りません。テキスト生成にも料金がかかる場合があります。</p>
              </>
            )}
            <div className="reader-actions">
              <button
                aria-busy={busy === "plan"}
                aria-describedby={recap && !previousEpisodeFetched ? "illustration-recap-body-unavailable" : undefined}
                className="btn btn--primary"
                disabled={!!busy || (recap ? !previousEpisodeFetched : !target)}
                onClick={() => void run("plan")}
                type="button"
              >{recap ? "あらすじと挿絵案を作る" : "挿絵案を作る"}</button>
            </div>
          </>
        )}
      </ReaderFloatingPanel>
    </dialog>
  );
}

function RecapSummary({ summary }: { summary?: string }) {
  return summary ? (
    <div className="reader-panel-card">
      <strong>前話のあらすじ</strong>
      <p>{summary}</p>
    </div>
  ) : null;
}
