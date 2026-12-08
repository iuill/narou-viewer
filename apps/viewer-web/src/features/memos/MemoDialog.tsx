import { notifyEpisodeIllustrationChanged } from "./illustrationEvents";
import { useCallback, useContext, useEffect, useRef, useState } from "react";
import { ReaderPanelWorkspaceContext } from "../reader/readerPanelWorkspace";
import { ReaderFloatingPanel } from "../../ReaderFloatingPanel";
import { ReaderImageViewer } from "../../ReaderImageViewer";
import { ApiResponseError } from "../../api/errors";
import { useDialogBackdropDismiss } from "../../hooks/useDialogBackdropDismiss";
import { useReaderImageViewer } from "../../hooks/useReaderImageViewer";
import {
  type EpisodeMemoImage, type EpisodeReference, type Memo, type MemoDraft,
  copyEpisodeMemoAsset, copyEpisodeReference, episodeReferenceImageUrl, listEpisodeReferences,
  listMemos, reorderMemos, uploadMemoAsset, writeMemo
} from "./api";
import { EpisodeReferenceCard } from "./EpisodeReferenceCard";
import { calculateImageViewerWidth } from "../reader/imageViewer";
import { MemoMarkdown } from "./MemoMarkdown";
import { displayMemoTitle } from "./model";

const emptyDraft = { title: "", body: "" };

export function MemoDialog({
  novelId,
  onClose,
  episodeImage,
  referenceEpisode
}: {
  novelId: string;
  onClose: () => void;
  episodeImage?: EpisodeMemoImage;
  referenceEpisode?: { index: string; label: string };
}) {
  const inReaderWorkspace = useContext(ReaderPanelWorkspaceContext) !== null;
  const [pendingEpisodeImage, setPendingEpisodeImage] = useState(episodeImage);
  const dialog = useRef<HTMLDialogElement>(null);
  const backdropEvents = useDialogBackdropDismiss(close);
  const textarea = useRef<HTMLTextAreaElement>(null);
  const imageStage = useRef<HTMLDivElement>(null);
  const [memos, setMemos] = useState<Memo[] | null>(null);
  const [memo, setMemo] = useState<Memo | null>(null);
  const [draft, setDraft] = useState<MemoDraft>(emptyDraft);
  const [view, setView] = useState<"list" | "detail" | "edit">("list");
  const [preview, setPreview] = useState(false);
  const [busy, setBusy] = useState<"save" | "upload" | "delete" | "order" | null>(null);
  const [error, setError] = useState("");
  const [conflict, setConflict] = useState<Memo | null>(null);
  const [deletedElsewhere, setDeletedElsewhere] = useState(false);
  const [uploadError, setUploadError] = useState("");
  const viewer = useReaderImageViewer();
  const [references, setReferences] = useState<{ index: string; items: EpisodeReference[]; failed?: boolean } | null>(null);
  const referenceIndex = referenceEpisode?.index;
  const activeReferences = references && references.index === referenceIndex ? references : null;

  useEffect(() => {
    if (!referenceIndex) return;
    const controller = new AbortController();
    void listEpisodeReferences(novelId, referenceIndex, controller.signal).then(
      (items) => {
        if (!controller.signal.aborted) setReferences({ index: referenceIndex, items });
      },
      () => {
        if (!controller.signal.aborted) setReferences({ index: referenceIndex, items: [], failed: true });
      }
    );
    return () => controller.abort();
  }, [novelId, referenceIndex]);

  const dirty = view === "edit" && (draft.title !== (memo?.title ?? "") || draft.body !== (memo?.body ?? ""));

  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void listMemos(novelId, controller.signal).then(
      (result) => setMemos(result.memos),
      (failure: unknown) => {
        if (!controller.signal.aborted) setError(errorMessage(failure));
      }
    );
    return () => controller.abort();
  }, [novelId]);

  useEffect(() => {
    if (!dirty && busy !== "upload" && busy !== "save") return;
    function protectDraft(event: BeforeUnloadEvent) {
      event.preventDefault();
      event.returnValue = "";
    }
    window.addEventListener("beforeunload", protectDraft);
    return () => window.removeEventListener("beforeunload", protectDraft);
  }, [dirty, busy]);

  function mayLeave() {
    return !busy && (!dirty || window.confirm("未保存の変更を破棄しますか？"));
  }

  function select(next: Memo | null, nextView: typeof view) {
    setMemo(next);
    setDraft(next ? { title: next.title, body: next.body } : emptyDraft);
    setView(nextView);
    setPreview(false);
    setConflict(null);
    setDeletedElsewhere(false);
    setError("");
    setUploadError("");
  }

  const save = useCallback(async (expected: Memo | null, input: MemoDraft) => {
    setBusy("save");
    setError("");
    setConflict(null);
    setDeletedElsewhere(false);
    try {
      const result = await writeMemo(novelId, input, expected);
      if (result.source?.kind === "episode_illustration") notifyEpisodeIllustrationChanged();
      setMemo(result);
      setMemos((current) => expected
        ? (current ?? []).map((item) => item.id === result.id ? result : item)
        : [...(current ?? []), result]);
      setDraft((current) => current === input ? { title: result.title, body: result.body } : current);
      return result;
    } catch (failure) {
      const latest = conflictMemo(failure);
      if (latest) setConflict(latest);
      else if (expected && failure instanceof ApiResponseError && failure.status === 404) setDeletedElsewhere(true);
      else setError(errorMessage(failure));
    } finally {
      setBusy(null);
    }
  }, [novelId]);

  useEffect(() => {
    if (!dirty || busy || error || conflict || deletedElsewhere) return;
    const timer = window.setTimeout(() => void save(memo, draft), 1500);
    return () => window.clearTimeout(timer);
  }, [busy, conflict, deletedElsewhere, dirty, draft, error, memo, save]);

  async function pasteEpisodeImage(target: Memo | null) {
    if (!pendingEpisodeImage || busy) return;
    setBusy("upload");
    setError("");
    try {
      const { assetId } = await copyEpisodeMemoAsset(novelId, pendingEpisodeImage);
      const source = !target ? { kind: "episode_asset" as const, episodeIndex: pendingEpisodeImage.episodeIndex } : undefined;
      const image = `![](memo-asset:${assetId})\n\n${pendingEpisodeImage.caption}`;
      select(target, "edit");
      setDraft({
        title: target?.title ?? "",
        body: target?.body ? `${target.body}\n\n${image}` : image,
        source
      });
      setPendingEpisodeImage(undefined);
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setBusy(null);
    }
  }

  async function saveReference(reference: EpisodeReference) {
    if (!referenceEpisode || busy) return;
    setBusy("upload");
    setError("");
    try {
      const { assetId } = await copyEpisodeReference(novelId, referenceEpisode.index, reference.id);
      const result = await save(null, {
        title: `${referenceEpisode.label}の資料`,
        body: `![](memo-asset:${assetId})\n\n${referenceEpisode.label}より · ${referenceSource(reference)}`
      });
      if (result) select(result, "detail");
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setBusy(null);
    }
  }

  async function addImages(files: File[]) {
    if (files.length === 0) return;
    if (busy) {
      setUploadError("処理中は画像を追加できません。完了後にもう一度追加してください。");
      return;
    }
    const position = textarea.current?.selectionStart ?? draft.body.length;
    setBusy("upload");
    setUploadError("");
    const links: string[] = [];
    try {
      for (const file of files) {
        const { assetId } = await uploadMemoAsset(novelId, file);
        links.push(`![](memo-asset:${assetId})`);
      }
    } catch (failure) {
      setUploadError(errorMessage(failure));
    } finally {
      if (links.length) {
        const insertion = `\n\n${links.join("\n\n")}\n\n`;
        setDraft({ ...draft, body: draft.body.slice(0, position) + insertion + draft.body.slice(position) });
        setError("");
        requestAnimationFrame(() => {
          textarea.current?.focus();
          textarea.current?.setSelectionRange(position + insertion.length, position + insertion.length);
        });
      }
      setBusy(null);
    }
  }

  async function remove(expected: Memo) {
    const notice = expected.source?.kind === "episode_illustration" ? "本文の挿絵も消えます。" : "";
    if (!window.confirm(`「${displayMemoTitle(expected.title)}」を削除しますか？${notice}`)) return;
    setBusy("delete");
    setError("");
    try {
      await writeMemo(novelId, emptyDraft, expected, "DELETE");
      if (expected.source?.kind === "episode_illustration") notifyEpisodeIllustrationChanged();
      setMemos((current) => (current ?? []).filter((item) => item.id !== expected.id));
      select(null, "list");
    } catch (failure) {
      const latest = conflictMemo(failure);
      if (latest) {
        select(latest, "detail");
        setMemos((current) => (current ?? []).map((item) => item.id === latest.id ? latest : item));
        setError("別の端末で更新されました。内容を確認してから削除してください。");
      } else setError(errorMessage(failure));
    } finally {
      setBusy(null);
    }
  }

  async function move(index: number, direction: -1 | 1) {
    if (!memos) return;
    const next = [...memos];
    [next[index], next[index + direction]] = [next[index + direction], next[index]];
    setBusy("order");
    setError("");
    try {
      await reorderMemos(novelId, next.map((item) => item.id));
      setMemos(next);
    } catch (failure) {
      setError(errorMessage(failure));
      try {
        setMemos((await listMemos(novelId)).memos);
      } catch {
        // Keep the displayed list available if refreshing also fails.
      }
    } finally {
      setBusy(null);
    }
  }

  function close() {
    if (viewer.imageViewer) viewer.closeImageViewer();
    else if (mayLeave()) onClose();
  }

  return (
    <dialog
      aria-label="作品メモ"
      className={inReaderWorkspace ? "memo-dialog reader-panel-native" : "memo-dialog"}
      data-reader-panel-interactive
      {...backdropEvents}
      onKeyDown={(event) => {
        if (event.key === "Escape" && viewer.imageViewer) {
          event.preventDefault();
          event.stopPropagation();
          viewer.closeImageViewer();
        }
      }}
      onCancel={(event) => { event.preventDefault(); close(); }}
      ref={dialog}
    >
      <ReaderFloatingPanel className="reader-overlay-panel--memo" onBeforeBack={() => !viewer.imageViewer && mayLeave()} onClose={close} role="region" title="作品メモ">
        {error ? <p role="alert">{error}</p> : null}
        {pendingEpisodeImage ? (
          <>
            <div className="reader-actions">
              <button disabled={(!memos && !error) || !!busy} onClick={() => void pasteEpisodeImage(null)} type="button">新規メモに貼る</button>
            </div>
            {busy ? <p role="status">画像を取り込み中…</p> : null}
            {memos?.map((item) => (
              <div className="reader-panel-card reader-panel-card--compact" key={item.id}>
                <button
                  className="reader-panel-link"
                  disabled={!!busy}
                  type="button"
                  onClick={() => void pasteEpisodeImage(item)}
                >
                  {displayMemoTitle(item.title)}に追記
                </button>
              </div>
            ))}
          </>
        ) : view === "list" ? (
          <>
            <div className="reader-actions">
              <button disabled={!memos || !!busy} onClick={() => select(null, "edit")} type="button">新規メモ</button>
            </div>
            {activeReferences?.failed ? <p role="status">この話の資料候補を読み込めませんでした。</p> : null}
            {referenceIndex && activeReferences?.items.length ? (
              <section aria-label="この話の資料候補">
                <h3>この話の資料候補</h3>
                {activeReferences.items.map((reference) => (
                  <EpisodeReferenceCard
                    key={`${referenceIndex}:${reference.id}`}
                    disabled={!!busy || !memos}
                    imageUrl={episodeReferenceImageUrl(novelId, referenceIndex, reference.id)}
                    onOpen={viewer.openImageViewer}
                    onSave={() => void saveReference(reference)}
                    saved={memos?.some((item) => item.body.includes(referenceSource(reference))) ?? false}
                    sourceUrl={reference.sourceUrl}
                  />
                ))}
              </section>
            ) : null}
            {memos?.length === 0 ? <p>メモはまだありません。</p> : null}
            {!memos && !error ? <p role="status">読み込み中…</p> : null}
            {memos?.map((item, index) => (
              <div className="reader-panel-card reader-panel-card--compact memo-list-item" key={item.id}>
                <button className="reader-panel-link" type="button" disabled={!!busy} onClick={() => select(item, "detail")}>
                  {displayMemoTitle(item.title)}
                </button>
                <button aria-label={`${displayMemoTitle(item.title)}を上に移動`} disabled={!!busy || index === 0} onClick={() => void move(index, -1)} type="button">↑</button>
                <button aria-label={`${displayMemoTitle(item.title)}を下に移動`} disabled={!!busy || index === memos.length - 1} onClick={() => void move(index, 1)} type="button">↓</button>
              </div>
            ))}
          </>
        ) : (
          <div className="reader-actions">
            <button disabled={!!busy} onClick={() => { if (mayLeave()) select(null, "list"); }} type="button">一覧へ</button>
            {view === "detail" && memo ? (
              <>
                <button disabled={!!busy} onClick={() => select(memo, "edit")} type="button">編集</button>
                <button disabled={!!busy} onClick={() => void remove(memo)} type="button">削除</button>
              </>
            ) : null}
            {view === "edit" ? (
              <button disabled={!!busy || !memo || dirty} onClick={() => select(memo, "detail")} type="button">閲覧へ</button>
            ) : null}
          </div>
        )}
        {view === "edit" ? (
          <div className="memo-editor">
            <label>タイトル<input disabled={busy === "upload"} value={draft.title} onChange={(event) => {
              setDraft({ ...draft, title: event.target.value }); setError("");
            }} /></label>
            <div className="reader-actions">
              <button aria-pressed={!preview} disabled={busy === "upload"} onClick={() => setPreview(false)} type="button">編集</button>
              <button aria-pressed={preview} disabled={busy === "upload"} onClick={() => setPreview(true)} type="button">プレビュー</button>
              <button disabled={!!busy || !!conflict || deletedElsewhere || (!dirty && !!memo)} onClick={() => void save(memo, draft)} type="button">保存</button>
            </div>
            {!preview ? (
              <>
                <label>本文（Markdown）
                  <textarea
                    disabled={busy === "upload"}
                    onChange={(event) => { setDraft({ ...draft, body: event.target.value }); setError(""); }}
                    onDragOver={(event) => event.preventDefault()}
                    onDrop={(event) => {
                      if (!event.dataTransfer.files.length) return;
                      event.preventDefault();
                      void addImages(Array.from(event.dataTransfer.files));
                    }}
                    onPaste={(event) => {
                      const files = Array.from(event.clipboardData.files).filter((file) => file.type.startsWith("image/"));
                      if (!files.length) return;
                      event.preventDefault();
                      void addImages(files);
                    }}
                    ref={textarea}
                    value={draft.body}
                    rows={8}
                  />
                </label>
                <label>画像を追加<input
                  accept="image/png,image/jpeg,image/webp,image/gif"
                  disabled={!!busy}
                  multiple
                  onChange={(event) => { void addImages(Array.from(event.target.files ?? [])); event.target.value = ""; }}
                  type="file"
                /></label>
              </>
            ) : null}
            {uploadError ? <p role="alert">{uploadError}</p> : null}
            {conflict ? (
              <div className="reader-panel-card">
                <p role="alert">別の端末で更新されました。</p>
                <div className="reader-actions">
                  <button type="button" onClick={() => {
                    setMemos((current) => (current ?? []).map((item) => item.id === conflict.id ? conflict : item));
                    select(conflict, "edit");
                  }}>相手の内容を読み込む</button>
                  <button type="button" onClick={() => void save(conflict, draft)}>こちらで上書き</button>
                </div>
              </div>
            ) : null}
            {deletedElsewhere ? (
              <div className="reader-panel-card">
                <p role="alert">別の端末でメモが削除されました。</p>
                <button type="button" onClick={() => {
                  setMemos((current) => (current ?? []).filter((item) => item.id !== memo?.id));
                  void save(null, draft);
                }}>新規メモとして保存</button>
              </div>
            ) : null}
            <p role="status">
              {busy === "save" ? "保存中…" : busy === "upload" ? "画像をアップロード中…" :
                conflict || deletedElsewhere || error ? "" : dirty ? "未保存" : memo ? "保存済み" : ""}
            </p>
          </div>
        ) : null}
        {view === "detail" || (view === "edit" && preview) ? (
          <article className="reader-panel-card">
            <h3>{displayMemoTitle(draft.title)}</h3>
            {memo?.source?.kind === "episode_illustration" && memo.source.episodeIndex !== null ? (
              <a className="reader-panel-link" href={`/?${new URLSearchParams({ novelId, episode: memo.source.episodeIndex })}`}>
                元の話を開く
              </a>
            ) : null}
            <MemoMarkdown body={draft.body} novelId={novelId} onOpenImage={viewer.openImageViewer} />
          </article>
        ) : null}
      </ReaderFloatingPanel>
      {viewer.imageViewer ? (
        <ReaderImageViewer
          imageViewer={viewer.imageViewer}
          imageViewerWidth={calculateImageViewerWidth(viewer.imageViewer, viewer.imageViewerZoomPercent)}
          isDragging={viewer.isImageViewerDragging}
          isInfoOpen={viewer.isImageViewerInfoOpen}
          onClose={viewer.closeImageViewer}
          onInfoOpenChange={viewer.setIsImageViewerInfoOpen}
          onPointerDown={viewer.handleImageViewerPointerDown}
          onPointerMove={viewer.handleImageViewerPointerMove}
          onPointerUp={viewer.handleImageViewerPointerUp}
          onZoomPercentChange={viewer.setImageViewerZoomPercent}
          stageRef={imageStage}
          zoomPercent={viewer.imageViewerZoomPercent}
        />
      ) : null}
    </dialog>
  );
}

function referenceSource(reference: EpisodeReference) {
  return `[出典を開く](<${reference.sourceUrl}>)`;
}

function errorMessage(error: unknown) {
  return error instanceof Error ? error.message : "作品メモを操作できませんでした。";
}

function conflictMemo(error: unknown): Memo | null {
  if (!(error instanceof ApiResponseError) || error.code !== "MEMO_VERSION_CONFLICT") return null;
  return (error.details as { current?: Memo } | null)?.current ?? null;
}
