import { AiSendConfirmation } from "../ai-generation/AiSendConfirmation";
import { type VolumeBoundary, resolveSpoilerBoundary, SpoilerBoundaryControl } from "../reader/SpoilerBoundaryControl";
import { useEffect, useMemo, useRef, useState } from "react";
import type { ImageViewerState } from "../../ReaderImageViewer";
import { ApiResponseError } from "../../api/errors";
import { listMemos, type Memo } from "../memos/api";
import { displayMemoTitle, memoTimeline, type MemoEpisode } from "../memos/model";
import {
  type WorldMapImagePricing,
  type WorldMapPreview,
  type WorldMapSession,
  type WorldMapStyle,
  adoptWorldMapCandidate,
  cancelWorldMap,
  candidateImageUrl,
  deleteWorldMap,
  getWorldMap,
  getWorldMapImagePricing,
  listWorldMaps,
  previewWorldMap,
  saveWorldMapPrompt,
  startWorldMap,
  startWorldMapCandidates,
  worldMapStyles
} from "./api";

const statusLabels = {
  spec_running: "地理情報を調べています…",
  prompt_running: "プロンプトを作っています…",
  prompt_ready: "プロンプトを作成しました",
  images_running: "地図画像を生成しています…",
  ready: "地図画像を作成しました",
  canceled: "中止",
  failed: "生成に失敗しました",
  interrupted: "生成が中断されました"
};

const relationLabels: Record<string, string> = {
  north_of: "の北", adjacent: "と隣接", across_sea: "の対岸",
  on_route: "への経路上", inside: "の中", distance: "との距離"
};

export function WorldMapPanel({
  episodes,
  novelId,
  episodeIndex,
  volume,
  boundaryEpisodeIndex,
  isFirstEpisode,
  includeCurrentEpisode,
  onIncludeCurrentEpisodeChange,
  onOpenTerms,
  onDirtyChange,
  onOpenImage
}: {
  episodes?: readonly MemoEpisode[];
  novelId: string;
  episodeIndex: string;
  volume?: VolumeBoundary;
  boundaryEpisodeIndex: string | null;
  isFirstEpisode: boolean;
  includeCurrentEpisode: boolean;
  onIncludeCurrentEpisodeChange: (include: boolean) => void;
  onOpenTerms: () => void | Promise<void>;
  onDirtyChange: (dirty: boolean) => void;
  onOpenImage: (image: ImageViewerState) => void;
}) {
  const [imageConfirmation, setImageConfirmation] = useState<"full" | "additional" | null>(null);
  const [searchOnly, setSearchOnly] = useState(false);
  const [style, setStyle] = useState<WorldMapStyle>("parchment");
  const [preview, setPreview] = useState<WorldMapPreview | null>(null);
  const [previewError, setPreviewError] = useState("");
  const [previewAttempt, setPreviewAttempt] = useState(0);
  const [pricing, setPricing] = useState<WorldMapImagePricing | null>(null);
  const [history, setHistory] = useState<WorldMapSession[]>([]);
  const [session, setSession] = useState<WorldMapSession | null>(null);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [copyNotice, setCopyNotice] = useState("");
  const [imageCount, setImageCount] = useState(4);
  const [adoption, setAdoption] = useState("");
  const [memos, setMemos] = useState<Memo[] | null>(null);
  const [memoError, setMemoError] = useState("");
  const timeline = useMemo(() => memoTimeline(episodes, episodeIndex), [episodes, episodeIndex]);
  const targets = memos?.filter((memo) => !timeline.hiddenGroup(memo));
  const [targetMemoId, setTargetMemoId] = useState("");
  const [includePlaces, setIncludePlaces] = useState(false);
  const [adoptionNotice, setAdoptionNotice] = useState("");
  const textarea = useRef<HTMLTextAreaElement>(null);
  const imageConfirmationRef = useRef<HTMLDivElement>(null);
  const latestPrompt = session?.prompts.at(-1);
  const dirty = latestPrompt !== undefined && draft !== latestPrompt.text;
  const running = session?.status === "spec_running" || session?.status === "prompt_running" || session?.status === "images_running";

  useEffect(() => {
    if (!imageConfirmation) return;
    const confirmation = imageConfirmationRef.current;
    confirmation?.focus({ preventScroll: true });
    confirmation?.scrollIntoView?.({ block: "nearest" });
  }, [imageConfirmation]);

  useEffect(() => {
    onDirtyChange(dirty);
    if (!dirty) return;
    function protectDraft(event: BeforeUnloadEvent) {
      event.preventDefault();
      event.returnValue = "";
    }
    window.addEventListener("beforeunload", protectDraft);
    return () => {
      window.removeEventListener("beforeunload", protectDraft);
      onDirtyChange(false);
    };
  }, [dirty, onDirtyChange]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: the attempt counter explicitly requests the same preview again.
  useEffect(() => {
    const controller = new AbortController();
    setPreview(null);
    setPreviewError("");
    if (!boundaryEpisodeIndex) return;
    void previewWorldMap(novelId, episodeIndex, boundaryEpisodeIndex, controller.signal).then(
      (next) => { if (!controller.signal.aborted) setPreview(next); },
      (failure: unknown) => { if (!controller.signal.aborted) setPreviewError(message(failure)); }
    );
    return () => controller.abort();
  }, [novelId, episodeIndex, boundaryEpisodeIndex, previewAttempt]);

  const imageModel = preview?.imageModel;
  useEffect(() => {
    const controller = new AbortController();
    if (imageModel) {
      void getWorldMapImagePricing(novelId, controller.signal).then(
        (result) => { if (!controller.signal.aborted) setPricing(result); },
        () => { if (!controller.signal.aborted) setPricing(null); }
      );
    }
    return () => controller.abort();
  }, [novelId, imageModel]);

  useEffect(() => {
    const controller = new AbortController();
    void listWorldMaps(novelId, controller.signal).then(
      (result) => { if (!controller.signal.aborted) setHistory(result.sessions); },
      (failure: unknown) => { if (!controller.signal.aborted) setError(message(failure)); }
    );
    return () => controller.abort();
  }, [novelId]);

  useEffect(() => {
    const controller = new AbortController();
    void listMemos(novelId, controller.signal).then(
      (result) => { if (!controller.signal.aborted) setMemos(result.memos); },
      (failure: unknown) => {
        if (controller.signal.aborted) return;
        setMemoError(message(failure));
        setMemos([]);
      }
    );
    return () => controller.abort();
  }, [novelId]);

  useEffect(() => {
    if (!session || !running) return;
    const controller = new AbortController();
    const timer = window.setTimeout(async () => {
      try {
        const next = await getWorldMap(novelId, session.sessionId, controller.signal);
        if (!controller.signal.aborted) {
          setSession(next);
          setDraft((current) => {
            const previous = session.prompts.at(-1)?.text ?? "";
            return current === previous ? next.prompts.at(-1)?.text ?? "" : current;
          });
          setHistory((items) => items.map((item) => item.sessionId === next.sessionId ? next : item));
        }
      } catch (failure) {
        if (!controller.signal.aborted) setError(message(failure));
      }
    }, 1200);
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [novelId, session, running]);

  const places = new Set([...(session?.spec?.regions ?? []), ...(session?.spec?.places ?? [])].map(
    (place) => `${place.name}（根拠: ${place.evidenceEpisodes.map((number) => `第${number}話`).join("、")}）`
  ));
  const relations = new Set((session?.spec?.relations ?? []).map(
    (relation) => `${relation.from} → ${relation.to}${relationLabels[relation.type]}${relation.detail ? `（${relation.detail}）` : ""}${relation.confidence === "low" ? "［不確か］" : ""}`
  ));

  function loadSession(next: WorldMapSession | null) {
    setImageConfirmation(null);
    setSession(next);
    setDraft(next?.prompts.at(-1)?.text ?? "");
    setCopyNotice("");
    setAdoption("");
    setAdoptionNotice("");
    setTargetMemoId("");
    setError("");
  }

  function mayReplaceDraft() {
    return !dirty || window.confirm("保存していないプロンプトの変更を破棄しますか？");
  }

  function historyWarning(item: WorldMapSession) {
    if (!preview) return "境界未確認";
    return item.boundaryEpisodeNumber > preview.boundaryEpisodeNumber ? "境界より先" : "";
  }

  function chooseSession(sessionId: string) {
    const next = history.find((item) => item.sessionId === sessionId) ?? null;
    if (next && next.sessionId === session?.sessionId) return;
    if (next && historyWarning(next)) {
      const notice = preview
        ? "現在のネタバレ境界より先の情報を含む可能性があります。"
        : "現在のネタバレ境界を確認できていません。";
      if (!window.confirm(`第${next.boundaryEpisodeNumber}話までの生成結果です。${notice}開きますか？`)) return;
    }
    if (mayReplaceDraft()) loadSession(next);
  }

  const imageEstimate = estimateImageCost(
    pricing?.imageModel === imageModel ? pricing : null,
    imageCount
  );

  const boundary = resolveSpoilerBoundary(
    preview ? String(preview.boundaryEpisodeNumber) : null,
    isFirstEpisode && !includeCurrentEpisode,
    { message: previewError || "ネタバレ境界を確認中…", error: Boolean(previewError) }
  );
  const hasExtractedTerms = preview !== null && (preview.termsReady || preview.termsProcessedThrough > 0);
  const canStart = boundary.canSubmit && preview !== null && preview.boundaryEpisodeIndex === boundaryEpisodeIndex && (hasExtractedTerms || preview.termsStatusUnknown || searchOnly) && !busy && !running;
  const confirmingFull = imageConfirmation === "full" && canStart && preview?.imageModel;
  const confirmingAdditional = imageConfirmation === "additional" && preview?.imageModel && latestPrompt && !running && !busy && !dirty;
  const termsNotice = preview?.termsStatusUnknown
    ? "用語の抽出状況は生成開始時に確認します。本文検索だけで続けることもできます。"
    : preview && preview.termsProcessedThrough > 0
      ? searchOnly
        ? `抽出済み用語は使わず、第${preview.boundaryEpisodeNumber}話までの本文を検索します。`
        : `第${preview.termsProcessedThrough}話までの抽出済み用語と、第${preview.boundaryEpisodeNumber}話までの本文検索で生成できます。`
      : "この範囲の用語抽出はまだありません。";

  async function start(candidateCount?: number) {
    if (!preview || !canStart || !mayReplaceDraft()) return;
    setImageConfirmation(null);
    setBusy(true);
    setError("");
    try {
      const args = [novelId, episodeIndex, preview.boundaryEpisodeIndex, style, searchOnly] as const;
      const next = candidateCount === undefined ? await startWorldMap(...args) : await startWorldMap(...args, candidateCount);
      loadSession(next);
      setHistory((items) => [next, ...items]);
    } catch (failure) {
      setError(message(failure));
    } finally {
      setBusy(false);
    }
  }

  async function save() {
    if (!session || !latestPrompt) return;
    setBusy(true);
    setError("");
    try {
      const saved = await saveWorldMapPrompt(novelId, session.sessionId, draft, latestPrompt.version);
      loadSession(saved);
      setHistory((items) => items.map((item) => item.sessionId === saved.sessionId ? saved : item));
    } catch (failure) {
      setError(message(failure));
    } finally {
      setBusy(false);
    }
  }

  async function manageSession(action: "images" | "cancel" | "delete") {
    if (!session || !mayReplaceDraft()) return;
    if (action === "images" && (!latestPrompt || !preview?.imageModel || busy || running || dirty)) return;
    if (action === "delete" && !window.confirm("この生成履歴と候補画像を削除しますか？")) return;
    setImageConfirmation(null);
    setBusy(true);
    setError("");
    try {
      if (action === "delete") {
        await deleteWorldMap(novelId, session.sessionId);
        setHistory((items) => items.filter((item) => item.sessionId !== session.sessionId));
        loadSession(null);
        return;
      }
      const next = action === "images" && latestPrompt
        ? await startWorldMapCandidates(novelId, session.sessionId, imageCount, latestPrompt.version)
        : await cancelWorldMap(novelId, session.sessionId);
      loadSession(next);
      setHistory((items) => items.map((item) => item.sessionId === next.sessionId ? next : item));
    } catch (failure) {
      setError(message(failure));
    } finally {
      setBusy(false);
    }
  }

  async function adopt() {
    if (!session || !adoption || !memos) return;
    setBusy(true);
    setError("");
    try {
      const target = targets?.find((item) => item.id === targetMemoId) ?? null;
      if (targetMemoId && !target) {
        setTargetMemoId("");
        setError("追加先を選び直してください。");
        return;
      }
      const saved = await adoptWorldMapCandidate(novelId, session.sessionId, adoption, target, includePlaces);
      updateMemo(saved);
      setAdoption("");
      setAdoptionNotice(`「${displayMemoTitle(timeline.titleFor(saved))}」に追加しました。`);
    } catch (failure) {
      if (failure instanceof ApiResponseError && failure.code === "MEMO_VERSION_CONFLICT") {
        const current = (failure.details as { current?: Memo } | null)?.current;
        if (current) updateMemo(current);
      }
      setError(message(failure));
    } finally {
      setBusy(false);
    }
  }

  function updateMemo(saved: Memo) {
    setMemos((items) => items?.some((item) => item.id === saved.id)
      ? items.map((item) => item.id === saved.id ? saved : item)
      : [...(items ?? []), saved]);
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(draft);
      setCopyNotice("コピーしました。");
    } catch {
      textarea.current?.focus();
      textarea.current?.select();
      setCopyNotice("プロンプトを選択しました。ブラウザのコピー操作でコピーできます。");
    }
  }

  return (
    <>
      <section className="reader-panel-card memo-editor">
        <h3>地図用プロンプトを作る</h3>
        <SpoilerBoundaryControl
          volume={volume}
          boundary={boundary}
          includeCurrentEpisode={includeCurrentEpisode}
          onChange={(include) => {
            setPreview(null);
            setPreviewError("");
            setImageConfirmation(null);
            setSearchOnly(false);
            onIncludeCurrentEpisodeChange(include);
          }}
        />
        {previewError ? <div className="reader-actions"><button className="btn" type="button" onClick={() => {
          setPreviewError("");
          setPreviewAttempt((attempt) => attempt + 1);
        }}>再読み込み</button></div> : null}
        {preview && !preview.termsReady ? (
          <>
            <p>{termsNotice}</p>
            <div className="reader-actions">
              <button className="btn" type="button" onClick={() => void onOpenTerms()}>用語タブを開く</button>
            </div>
          </>
        ) : null}
        {preview ? <label>
          <span><input type="checkbox" checked={searchOnly} onChange={(event) => {
            setSearchOnly(event.target.checked);
            setImageConfirmation(null);
          }} /> 本文検索だけで続ける</span>
        </label> : null}
        {preview && (searchOnly || (!hasExtractedTerms && !preview.termsStatusUnknown)) ? <p>本文検索だけで進めると、地名や位置関係の精度が下がる場合があります。</p> : null}
        <label>
          画風
          <select value={style} onChange={(event) => setStyle(event.target.value as WorldMapStyle)}>
            {Object.entries(worldMapStyles).map(([id, label]) => <option value={id} key={id}>{label}</option>)}
          </select>
        </label>
        <p>生成すると、境界内の本文の一部{searchOnly ? "" : "と用語"}が設定先の AI provider に送信されます。検索ツールは最大{preview?.toolLimit ?? 20}回使います。AI の利用料金が発生する場合があります。モデルの知識により、境界外の情報が混ざる可能性があります。</p>
        {preview?.imageModel ? (
          <label>
            画像の枚数（{preview.imageModel}）
            <select value={imageCount} onChange={(event) => setImageCount(Number(event.target.value))}>
              {[1, 2, 3, 4].map((count) => <option value={count} key={count}>{count} 枚</option>)}
            </select>
            {imageEstimate ? <span>画像の目安料金 {imageEstimate}</span> : null}
          </label>
        ) : null}
        <div className="reader-actions">
          {preview?.imageModel ? <button className="btn" type="button" disabled={!canStart} onClick={() => setImageConfirmation("full")}>
            地図画像まで生成
          </button> : null}
          <button className={confirmingFull || confirmingAdditional ? "btn" : "btn btn--primary"} type="button" disabled={!canStart} onClick={() => void start()}>
            地理情報とプロンプトを生成
          </button>
        </div>
        {confirmingFull ? (
          <div className="memo-editor" ref={imageConfirmationRef} tabIndex={-1}>
            <AiSendConfirmation
              sends={[
                { content: searchOnly ? "境界内の本文の一部" : "境界内の本文の一部と用語", destination: "設定済みのAIプロバイダー" },
                { content: "地図用プロンプト", destination: "OpenRouter" }
              ]}
              models={[{ kind: "text", modelId: preview.textModel }, { kind: "image", modelId: preview.imageModel }]}
              imageCount={imageCount}
              estimatedImageCost={imageEstimate}
              note="テキスト生成の料金は画像の目安に含みません。"
            />
            <div className="reader-actions">
              <button className="btn" type="button" onClick={() => setImageConfirmation(null)}>キャンセル</button>
              <button className="btn btn--primary" type="button" onClick={() => void start(imageCount)}>生成を開始</button>
            </div>
          </div>
        ) : null}
      </section>
      {history.length ? (
        <label className="reader-panel-card memo-editor">
          生成履歴
          <select disabled={busy} value={session?.sessionId ?? ""} onChange={(event) => chooseSession(event.target.value)}>
            <option value="">選択する</option>
            {history.map((item) => {
              const warning = historyWarning(item);
              return (
                <option key={item.sessionId} value={item.sessionId}>{warning ? `${warning}・` : ""}第{item.boundaryEpisodeNumber}話まで・{worldMapStyles[item.stylePreset]}・{statusLabels[item.status]}</option>
              );
            })}
          </select>
        </label>
      ) : null}
      {error ? <p role="alert">{error}</p> : null}
      {running && error ? <button className="btn" type="button" onClick={() => { setError(""); if (session) setSession({ ...session }); }}>生成状況を再取得</button> : null}
      {session ? (
        <section className="reader-panel-card memo-editor">
          <p role="status">第{session.boundaryEpisodeNumber}話まで・{statusLabels[session.status]}</p>
          {session.error ? <p role="alert">{session.error}</p> : null}
          {session.status === "images_running" ? <p>{session.candidates?.filter((item) => item.status !== "pending").length} / {session.candidates?.length} 枚処理済み</p> : null}
          {session.candidates?.length ? (
            <>
              <div className="world-map-candidates">
                {session.candidates.map((item, index) => {
                  const title = `地図候補 ${index + 1}`;
                  const src = candidateImageUrl(novelId, session.sessionId, item.candidateId);
                  return (
                    <div className="reader-panel-card reader-panel-card--compact" key={item.candidateId}>
                      {item.status === "ready" ? (
                        <>
                          <button type="button" className="memo-image-button" onClick={() => onOpenImage({ src, alt: title, title, originalUrl: null, naturalWidth: null, naturalHeight: null })}>
                            <img loading="lazy" src={src} alt={title} />
                          </button>
                          <button className="btn btn--tonal" type="button" disabled={busy} onClick={() => { setAdoption(item.candidateId); setAdoptionNotice(""); }}>メモに追加</button>
                        </>
                      ) : <span>{title}・{({ pending: "待機中", failed: "失敗", canceled: "中止", interrupted: "中断" })[item.status]}</span>}
                    </div>
                  );
                })}
              </div>
              <p>生成履歴と候補画像は最終更新から30日で削除されます。メモに追加した画像はメモに残ります。</p>
            </>
          ) : null}
          {adoption ? (
            <div className="reader-panel-card reader-panel-card--compact memo-editor">
              <label>
                追加先
                <select disabled={!memos} value={targetMemoId} onChange={(event) => setTargetMemoId(event.target.value)}>
                  <option value="">新規メモ</option>
                  {targets?.map((item) => <option value={item.id} key={item.id}>{displayMemoTitle(timeline.titleFor(item))}</option>)}
                </select>
              </label>
              <label><span><input type="checkbox" checked={includePlaces} onChange={(event) => setIncludePlaces(event.target.checked)} /> 地名一覧も追加する</span></label>
              {memoError ? <p role="alert">{memoError}</p> : !memos ? <p role="status">作品メモを読み込み中…</p> : null}
              <div className="reader-actions">
                <button className="btn" type="button" onClick={() => setAdoption("")}>キャンセル</button>
                <button className="btn btn--primary" type="button" disabled={busy || !memos} onClick={() => void adopt()}>追加する</button>
              </div>
              <p>新規メモは地図の参照範囲の最終話から表示します。追記先は表示中のメモから選べます。</p>
            </div>
          ) : null}
          {adoptionNotice ? <p role="status">{adoptionNotice}</p> : null}
          {session.spec ? (
            <>
              <h3>{session.spec.worldName || "地理情報"}</h3>
              {places.size ? <ul>{[...places].map((place) => <li key={place}>{place}</li>)}</ul> : <p>地名を確認できませんでした。</p>}
              {relations.size ? <ul>{[...relations].map((relation) => <li key={relation}>{relation}</li>)}</ul> : null}
              {[...new Set(session.spec.uncertain)].map((note) => <p key={note}>{note}</p>)}
            </>
          ) : null}
          {latestPrompt ? (
            <>
              <label>
                プロンプト（版 {latestPrompt.version}）
                <textarea rows={7} ref={textarea} value={draft} disabled={busy} onChange={(event) => setDraft(event.target.value)} />
              </label>
              <div className="reader-actions">
                <button className="btn" type="button" onClick={() => void copy()}>プロンプトをコピー</button>
                <button className="btn btn--primary" type="button" disabled={busy || !dirty || !draft.trim()} onClick={() => void save()}>新しい版として保存</button>
              </div>
              {copyNotice ? <p role="status">{copyNotice}</p> : null}
            </>
          ) : null}
          <div className="reader-actions">
            {running ? <button className="btn btn--danger" type="button" disabled={busy} onClick={() => void manageSession("cancel")}>中止</button> : (
              <>
                <button className="btn btn--danger" type="button" disabled={busy} onClick={() => void manageSession("delete")}>生成履歴を削除</button>
                {preview?.imageModel && latestPrompt ? <button className="btn" type="button" disabled={busy || dirty} onClick={() => setImageConfirmation("additional")}>
                  {session.candidates?.length ? "もう一回画像を生成" : "画像を生成"}
                </button> : null}
              </>
            )}
          </div>
          {confirmingAdditional ? (
            <div className="memo-editor" ref={imageConfirmationRef} tabIndex={-1}>
              <AiSendConfirmation
                sends={[{ content: "地図用プロンプト", destination: "OpenRouter" }]}
                models={[{ kind: "image", modelId: preview.imageModel }]}
                imageCount={imageCount}
                estimatedImageCost={imageEstimate}
              />
              <div className="reader-actions">
                <button className="btn" type="button" onClick={() => setImageConfirmation(null)}>キャンセル</button>
                <button className="btn btn--primary" type="button" onClick={() => void manageSession("images")}>生成を開始</button>
              </div>
            </div>
          ) : null}
        </section>
      ) : null}
    </>
  );
}

function message(failure: unknown) {
  if (failure instanceof ApiResponseError && (failure.status === 502 || failure.status === 503 || failure.status === 504)) {
    return `地図のサーバーに接続できませんでした（${failure.status}）。時間をおいて再試行してください。`;
  }
  if (failure instanceof ApiResponseError && /^\s*</.test(failure.message)) {
    return `地図の情報を取得できませんでした（${failure.status}）。`;
  }
  return failure instanceof Error ? failure.message : "地図用プロンプトを取得できませんでした。";
}

function estimateImageCost(preview: WorldMapImagePricing | null, count: number): string {
  if (preview?.imageCostMinUsd === undefined || preview.imageCostMaxUsd === undefined) return "";
  const usd = new Intl.NumberFormat("en-US", {
    style: "currency", currency: "USD", maximumFractionDigits: 4
  });
  const low = usd.format(preview.imageCostMinUsd * count);
  const high = usd.format(preview.imageCostMaxUsd * count);
  return low === high ? low : `${low}〜${high}`;
}
