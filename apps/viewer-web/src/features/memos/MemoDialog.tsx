import { notifyEpisodeIllustrationChanged } from "./illustrationEvents";
import { useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { ReaderPanelWorkspaceContext } from "../reader/readerPanelWorkspace";
import { ReaderFloatingPanel } from "../../ReaderFloatingPanel";
import { ReaderImageViewer } from "../../ReaderImageViewer";
import { ApiResponseError } from "../../api/errors";
import { useDialogBackdropDismiss } from "../../hooks/useDialogBackdropDismiss";
import { useReaderImageViewer } from "../../hooks/useReaderImageViewer";
import {
  type EpisodeMemoImage, type EpisodeReference, type Memo, type MemoDraft,
  copyEpisodeMemoAsset, fetchEpisodeReferenceImage, listEpisodeReferences,
  listMemos, uploadMemoAsset, writeMemo
} from "./api";
import { calculateImageViewerWidth, type ImageViewerState } from "../reader/imageViewer";
import { MemoMarkdown } from "./MemoMarkdown";
import { MemoList, useMemoList } from "./MemoList";
import { displayMemoTitle, memoTimeline, type MemoEpisode, sortMemos, type MemoSortOrder } from "./model";

const emptyDraft = { title: "", body: "" };

type ReferenceImage = {
  kind: "reference";
  file: File;
  title: string;
  caption: string;
};
type PendingImage = { kind: "episode"; image: EpisodeMemoImage } | ReferenceImage;
type ReferencePreview = { image: ImageViewerState; attachment: ReferenceImage };

export function MemoDialog({
  inline = false,
  episodes,
  lastReadEpisodeIndex,
  novelId,
  onClose,
  onJumpToEpisode,
  episodeImage,
  referenceEpisode
}: {
  inline?: boolean;
  episodes?: readonly MemoEpisode[];
  lastReadEpisodeIndex?: string | null;
  novelId: string;
  onClose: () => void;
  onJumpToEpisode?: (episodeIndex: string, position: number, illustrationMemoId?: string) => boolean;
  episodeImage?: EpisodeMemoImage;
  referenceEpisode?: { index: string; label: string };
}) {
  const inReaderWorkspace = useContext(ReaderPanelWorkspaceContext) !== null;
  const [pendingImage, setPendingImage] = useState<PendingImage | undefined>(
    episodeImage ? { kind: "episode", image: episodeImage } : undefined
  );
  const dialog = useRef<HTMLDialogElement>(null);
  const backdropEvents = useDialogBackdropDismiss(close);
  const textarea = useRef<HTMLTextAreaElement>(null);
  const imageStage = useRef<HTMLDivElement>(null);
  const [memos, setMemos] = useState<Memo[] | null>(null);
  const [sortOrder, setSortOrder] = useState<MemoSortOrder>("created-desc");
  const sortedMemos = useMemo(() => sortMemos(memos ?? [], sortOrder), [memos, sortOrder]);
  const [memo, setMemo] = useState<Memo | null>(null);
  const [draft, setDraft] = useState<MemoDraft>(emptyDraft);
  const [view, setView] = useState<"list" | "detail" | "edit">("list");
  const [returnView, setReturnView] = useState<"list" | "detail">("list");
  const [preview, setPreview] = useState(false);
  const [busy, setBusy] = useState<"save" | "upload" | "delete" | null>(null);
  const [error, setError] = useState("");
  const [memoLoadError, setMemoLoadError] = useState("");
  const [referencePreviewError, setReferencePreviewError] = useState("");
  const [conflict, setConflict] = useState<Memo | null>(null);
  const [deletedElsewhere, setDeletedElsewhere] = useState(false);
  const [uploadError, setUploadError] = useState("");
  const viewer = useReaderImageViewer();
  const [references, setReferences] = useState<{ index: string; items: EpisodeReference[]; failed?: boolean } | null>(null);
  const referenceIndex = referenceEpisode?.index;
  const initialBoundary = episodeImage?.episodeIndex ?? referenceIndex;
  const current = initialBoundary ?? lastReadEpisodeIndex ?? null;
  const timeline = useMemo(() => memoTimeline(episodes, current), [episodes, current]);
  const list = useMemoList(sortedMemos, timeline, current);
  const index = list.all.findIndex((item) => item.id === memo?.id);
  const previous = list.all[index - 1];
  const next = index < 0 ? undefined : list.all[index + 1];
  const boundary = draft.visibleFromEpisodeIndex;
  const illustrationMemoId = memo?.source?.kind === "episode_illustration" && memo.source.position ? memo.id : undefined;
  const savedDisplayTitle = memo ? timeline.titleFor(memo) : "";
  const editorTitle = memo && draft.title === memo.title ? savedDisplayTitle : draft.title;
  const boundaryOptions = useMemo(() => view === "edit" && Array.from(timeline.entries, ([index, entry]) => (
    <option key={index} value={index}>{entry.label}{index === current ? "（現在）" : ""}</option>
  )), [timeline, current, view]);
  const activeReferences = references && references.index === referenceIndex ? references : null;
  const referencePreviews = useRef(new Map<string, ReferencePreview>());
  const previewRequest = useRef<AbortController | null>(null);
  const [loading, setLoadingReference] = useState<{ index: string; id: string } | null>(null);
  const loadingReference = loading?.index === referenceIndex ? loading?.id ?? null : null;
  const locked = !!busy || loadingReference !== null;
  const [openReferenceId, setOpenReferenceId] = useState<string | null>(null);
  const referenceCandidate = openReferenceId === null ? undefined : referencePreviews.current.get(openReferenceId);
  const openReference = referenceCandidate?.image === viewer.imageViewer ? referenceCandidate : undefined;

  useEffect(() => {
    setReferencePreviewError("");
    if (!referenceIndex) return;
    const controller = new AbortController();
    const previews = referencePreviews.current;
    void listEpisodeReferences(novelId, referenceIndex, controller.signal).then(
      (items) => {
        if (!controller.signal.aborted) setReferences({ index: referenceIndex, items });
      },
      () => {
        if (!controller.signal.aborted) setReferences({ index: referenceIndex, items: [], failed: true });
      }
    );
    return () => {
      controller.abort();
      previewRequest.current?.abort();
      previewRequest.current = null;
      for (const { image } of previews.values()) URL.revokeObjectURL(image.src);
      previews.clear();
    };
  }, [novelId, referenceIndex]);

  const dirty = view === "edit" && (draft.title !== (memo?.title ?? "") || draft.body !== (memo?.body ?? "") ||
    (memo !== null && boundary !== memo.visibleFromEpisodeIndex));

  const showPanel = !inline || view === "edit";
  const showDialog = showPanel || !!viewer.imageViewer;

  useEffect(() => {
    if (!showDialog) return;
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, [showDialog]);

  useEffect(() => {
    const controller = new AbortController();
    void listMemos(novelId, controller.signal).then(
      (result) => {
        if (controller.signal.aborted) return;
        setMemos(result.memos);
        setMemoLoadError("");
      },
      (failure: unknown) => {
        if (!controller.signal.aborted) setMemoLoadError(errorMessage(failure));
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

  function navigate(target: Memo) {
    if (!memo) return;
    const from = timeline.volumeFor(memo);
    const to = timeline.volumeFor(target);
    if (from && to && from.id !== to.id && !window.confirm(`「${to.name}」のメモに移動しますか？`)) return;
    select(target, "detail");
  }

  function mayLeave() {
    return !busy && (!dirty || window.confirm("未保存の変更を破棄しますか？"));
  }

  function select(next: Memo | null, nextView: typeof view) {
    // 自動保存で新規メモにも ID が付くので、戻り先は編集に入った時点で決める。
    if (inline && nextView === "edit" && view !== "edit") setReturnView(view);
    setMemo(next);
    setDraft(next
      ? { title: next.title, body: next.body, visibleFromEpisodeIndex: next.visibleFromEpisodeIndex }
      : { ...emptyDraft, visibleFromEpisodeIndex: initialBoundary });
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
      setDraft((current) => current === input ? { title: result.title, body: result.body, visibleFromEpisodeIndex: result.visibleFromEpisodeIndex } : current);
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

  async function pasteImage(target: Memo | null) {
    if (!pendingImage || busy) return;
    setBusy("upload");
    setError("");
    try {
      const { assetId } = await (pendingImage.kind === "episode"
        ? copyEpisodeMemoAsset(novelId, pendingImage.image)
        : uploadMemoAsset(novelId, pendingImage.file));
      const source = !target && pendingImage.kind === "episode"
        ? { kind: "episode_asset" as const, episodeIndex: pendingImage.image.episodeIndex } : undefined;
      const caption = pendingImage.kind === "episode" ? pendingImage.image.caption : pendingImage.caption;
      const image = `![](memo-asset:${assetId})\n\n${caption}`;
      select(target, "edit");
      setDraft({
        visibleFromEpisodeIndex: target ? target.visibleFromEpisodeIndex : initialBoundary,
        title: target?.title ?? (pendingImage.kind === "reference" ? pendingImage.title : ""),
        body: target?.body ? `${target.body}\n\n${image}` : image,
        source
      });
      setPendingImage(undefined);
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setBusy(null);
    }
  }

  async function previewReference(reference: EpisodeReference) {
    if (!referenceEpisode || busy || previewRequest.current) return;
    setReferencePreviewError("");
    const cached = referencePreviews.current.get(reference.id);
    if (cached) {
      setOpenReferenceId(reference.id);
      viewer.openImageViewer(cached.image);
      return;
    }
    const controller = new AbortController();
    previewRequest.current = controller;
    setLoadingReference({ index: referenceEpisode.index, id: reference.id });
    let objectUrl: string | undefined;
    try {
      const file = await fetchEpisodeReferenceImage(novelId, referenceEpisode.index, reference.id, controller.signal);
      if (controller.signal.aborted) return;
      objectUrl = URL.createObjectURL(file);
      const decoded = new Image();
      decoded.src = objectUrl;
      await decoded.decode();
      if (controller.signal.aborted) return;
      const image = {
        src: objectUrl,
        originalUrl: reference.sourceUrl,
        title: "資料画像",
        alt: "資料画像",
        naturalWidth: decoded.naturalWidth,
        naturalHeight: decoded.naturalHeight
      };
      referencePreviews.current.set(reference.id, {
        image,
        attachment: {
          kind: "reference",
          file,
          title: `${referenceEpisode.label}の資料`,
          caption: `${referenceEpisode.label}より · [出典を開く](<${reference.sourceUrl}>)`
        }
      });
      objectUrl = undefined;
      setOpenReferenceId(reference.id);
      viewer.openImageViewer(image);
    } catch {
      if (!controller.signal.aborted) setReferencePreviewError("資料画像を表示できませんでした。出典から確認できます。");
    } finally {
      if (objectUrl) URL.revokeObjectURL(objectUrl);
      if (previewRequest.current === controller) {
        previewRequest.current = null;
        setLoadingReference(null);
      }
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

  async function remove(target: Memo | Memo[]) {
    const items = Array.isArray(target) ? target : [target];
    const question = Array.isArray(target) ? `選択したメモ${target.length}件を削除しますか？`
      : `「${displayMemoTitle(timeline.titleFor(target))}」を削除しますか？`;
    const illustration = items.some((item) => item.source?.kind === "episode_illustration");
    const recap = items.some((item) => item.source?.kind === "episode_recap");
    if (!window.confirm(question + (illustration ? "本文の挿絵も消えます。" : "")
      + (recap ? "AI挿絵パネルの前話の振り返りも消えます。" : ""))) return false;
    setBusy("delete");
    setError("");
    const removed = new Set<string>();
    try {
      for (const item of items) {
        try {
          await writeMemo(novelId, emptyDraft, item, "DELETE");
        } catch (failure) {
          // 別端末で削除済みなら一覧から除き、残りの処理を続ける。
          if (!(failure instanceof ApiResponseError && failure.status === 404)) throw failure;
        }
        removed.add(item.id);
      }
      select(null, "list");
      return true;
    } catch (failure) {
      const latest = conflictMemo(failure);
      const progress = items.length > 1 ? `${items.length}件中${removed.size}件を削除し、中断しました。` : "";
      if (latest) {
        select(latest, "detail");
        setMemos((current) => (current ?? []).map((item) => item.id === latest.id ? latest : item));
        setError(`${progress}別の端末で更新されました。内容を確認してから削除してください。`);
      } else setError(progress + errorMessage(failure));
      return false;
    } finally {
      setMemos((current) => (current ?? []).filter((item) => !removed.has(item.id)));
      if (items.some((item) => removed.has(item.id) && item.source?.kind === "episode_illustration")) {
        notifyEpisodeIllustrationChanged();
      }
      setBusy(null);
    }
  }

  function closeImage() {
    if (!showPanel) dialog.current?.close();
    setOpenReferenceId(null);
    viewer.closeImageViewer();
  }

  function close() {
    if (viewer.imageViewer) {
      closeImage();
      return;
    }
    if (!mayLeave()) return;
    if (inline) {
      dialog.current?.close();
      select(returnView === "detail" ? memo : null, returnView);
    } else onClose();
  }

  function renderContent(mode: typeof view) {
    return (
      <>
        {busy === "delete" && <p role="status">削除中…</p>}
        {mode === view && error ? <p role="alert">{error}</p> : null}
        {mode === "list" && memoLoadError ? <p role="alert">{memoLoadError}</p> : null}
        {pendingImage ? (
          <>
            <div className="reader-actions">
              <button disabled={(!memos && !memoLoadError) || !!busy} onClick={() => void pasteImage(null)} type="button">新規メモに貼る</button>
              {pendingImage.kind === "reference" ? (
                <button disabled={!!busy} onClick={() => { setPendingImage(undefined); setError(""); }} type="button">資料候補に戻る</button>
              ) : null}
            </div>
            {busy ? <p role="status">画像を取り込み中…</p> : null}
            <MemoList list={list} disabled={!!busy}
              append onSelect={(item) => void pasteImage(item)} />
          </>
        ) : mode === "list" ? (
          <>
            <div className="reader-actions">
              <button aria-haspopup={inline ? "dialog" : undefined} disabled={!memos || locked} onClick={() => select(null, "edit")} type="button">新規メモ</button>
            </div>
            {activeReferences?.failed ? <p role="status">この話の資料候補を読み込めませんでした。</p> : null}
            {referenceIndex && activeReferences?.items.length ? (
              <section aria-label="この話の資料候補">
                <h3>この話の資料候補</h3>
                {referencePreviewError ? <p role="alert">{referencePreviewError}</p> : null}
                {activeReferences.items.map((reference, index) => (
                  <div className="reader-panel-card reader-panel-card--compact" key={reference.id}>
                    {activeReferences.items.length > 1 ? <p>候補 {index + 1}</p> : null}
                    <div className="reader-actions">
                      <button
                        disabled={locked}
                        type="button"
                        onClick={() => void previewReference(reference)}
                      >
                        {loadingReference === reference.id ? "画像を読み込み中…" : "画像を見る"}
                      </button>
                      <a className="reader-panel-link" href={reference.sourceUrl} target="_blank" rel="noreferrer">出典を開く</a>
                    </div>
                  </div>
                ))}
              </section>
            ) : null}
            {memos?.length === 0 ? <p>メモはまだありません。</p> : null}
            {!memos && !memoLoadError ? <p role="status">読み込み中…</p> : null}
            {sortedMemos.length > 0 ? (
              <label className="reader-settings-field">
                <span>並び順</span>
                <select value={sortOrder} onChange={(event) => setSortOrder(event.currentTarget.value as MemoSortOrder)}>
                  <option value="created-desc">作成日時（新しい順）</option>
                  <option value="created-asc">作成日時（古い順）</option>
                </select>
              </label>
            ) : null}
            {/* 開閉状態は親で保持し、読書位置が変わったら一覧内の選択もリセットする。 */}
            <MemoList key={current} list={list} disabled={locked}
              onRemove={remove}
              onSelect={(item) => select(item, "detail")} />
          </>
        ) : mode === "detail" || !inline ? (
          <div className="reader-actions">
            <button disabled={!!busy} onClick={() => { if (mayLeave()) select(null, "list"); }} type="button">一覧へ</button>
            {mode === "detail" && memo ? (
              <>
                <button disabled={!!busy || !previous} onClick={() => previous && navigate(previous)} type="button">前へ</button>
                <button disabled={!!busy || !next} onClick={() => next && navigate(next)} type="button">次へ</button>
                <button aria-haspopup={inline ? "dialog" : undefined} disabled={!!busy} onClick={() => select(memo, "edit")} type="button">編集</button>
                <button className="btn btn--danger" disabled={!!busy} onClick={() => void remove(memo)} type="button">削除</button>
              </>
            ) : null}
            {mode === "edit" ? (
              <button disabled={!!busy || !memo || dirty} onClick={() => select(memo, "detail")} type="button">閲覧へ</button>
            ) : null}
          </div>
        ) : null}
        {mode === "edit" ? (
          <div className="memo-editor">
            <label>表示開始
              <select disabled={busy === "upload"} value={boundary ?? ""} onChange={(event) => {
                setDraft({ ...draft, visibleFromEpisodeIndex: event.currentTarget.value || undefined });
                setError("");
              }}>
                <option value="">常に表示</option>
                {boundary && !timeline.entries.has(boundary) && <option value={boundary}>{episodes ? "対象の話が見つかりません" : "目次を取得できていません"}</option>}
                {boundaryOptions}
              </select>
            </label>
            <label>タイトル<input disabled={busy === "upload"} value={editorTitle} onChange={(event) => {
              const value = event.currentTarget.value;
              setDraft({ ...draft, title: memo && value === savedDisplayTitle ? memo.title : value });
              setError("");
            }} /></label>
            <div className="reader-actions">
              <button aria-pressed={!preview} disabled={busy === "upload"} onClick={() => setPreview(false)} type="button">編集</button>
              <button aria-pressed={preview} disabled={busy === "upload"} onClick={() => setPreview(true)} type="button">プレビュー</button>
              <button aria-busy={busy === "save"} className="btn btn--primary" disabled={!!busy || !!conflict || deletedElsewhere || (!dirty && !!memo)} onClick={() => void save(memo, draft)} type="button">保存</button>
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
                  className="file-input"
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
                <button className="btn btn--primary" type="button" onClick={() => {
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
        {mode === "detail" || (mode === "edit" && preview) ? (
          <article className="reader-panel-card">
            <h3>{displayMemoTitle(mode === "detail" ? savedDisplayTitle : editorTitle)}</h3>
            {(memo?.source?.kind === "episode_illustration" || memo?.source?.kind === "episode_recap") && memo.source.episodeIndex !== null ? (
              <a
                className="reader-panel-link"
                href={`/?${new URLSearchParams({ novelId, episode: memo.source.episodeIndex, pos: "0", ...(illustrationMemoId ? { illustrationMemoId } : {}) })}`}
                onClick={(event) => {
                  const index = memo.source?.episodeIndex;
                  if (!onJumpToEpisode || !index || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
                  event.preventDefault();
                  if (mayLeave() && onJumpToEpisode(index, 0, illustrationMemoId)) onClose();
                }}
              >
                元の話を開く
              </a>
            ) : null}
            {memo?.source?.kind === "episode_recap" && memo.source.summary ? (
              <>
                <h4>前話のあらすじ</h4>
                <p>{memo.source.summary}</p>
              </>
            ) : null}
            <MemoMarkdown body={mode === "detail" ? memo?.body ?? "" : draft.body} novelId={novelId} onOpenImage={viewer.openImageViewer} />
          </article>
        ) : null}
      </>
    );
  }

  const panelClass = inReaderWorkspace ? "overlay overlay--dialog memo-dialog reader-panel-native" : "overlay overlay--dialog memo-dialog";
  const modal = showDialog && (
    <dialog
      aria-label={showPanel ? "作品メモ" : "メモ画像"}
      className={showPanel ? panelClass : "memo-image-dialog"}
      data-reader-panel-interactive
      {...backdropEvents}
      onKeyDown={(event) => {
        if (event.key === "Escape" && viewer.imageViewer) {
          event.preventDefault();
          event.stopPropagation();
          closeImage();
        }
      }}
      onCancel={(event) => { event.preventDefault(); close(); }}
      ref={dialog}
    >
      {showPanel && (
        <ReaderFloatingPanel className="reader-overlay-panel--memo" onBeforeBack={() => !viewer.imageViewer && mayLeave()} onClose={close} role="region" title="作品メモ">
          {renderContent(view)}
        </ReaderFloatingPanel>
      )}
      {viewer.imageViewer ? (
        <ReaderImageViewer
          imageViewer={viewer.imageViewer}
          imageViewerWidth={calculateImageViewerWidth(viewer.imageViewer, viewer.imageViewerZoomPercent)}
          isDragging={viewer.isImageViewerDragging}
          isInfoOpen={viewer.isImageViewerInfoOpen}
          onClose={closeImage}
          onPasteToMemo={openReference ? () => {
            closeImage();
            setPendingImage(openReference.attachment);
          } : undefined}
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

  return (
    <>
      {inline && <div className="memo-inline">{renderContent(view === "edit" ? returnView : view)}</div>}
      {modal}
    </>
  );
}

function errorMessage(error: unknown) {
  return error instanceof Error ? error.message : "作品メモを操作できませんでした。";
}

function conflictMemo(error: unknown): Memo | null {
  if (!(error instanceof ApiResponseError) || error.code !== "MEMO_VERSION_CONFLICT") return null;
  return (error.details as { current?: Memo } | null)?.current ?? null;
}
