import { useEffect, useRef, useState } from "react";
import { apiFetch, mutateJson, requestJson } from "../../api/http";
import { ApiResponseError } from "../../api/errors";

export type Volume = { sourceName?: string; workId: number; revision: number; identifier: string; id: number; siteWorkId: string; series: string; label: string; title: string; date: string };
type Preview = {
  importId: string;
  replacementVolumeId?: number;
  chapterMappingChanged?: boolean;
  volumes: Volume[];
  book: {
    identifier: string;
    series: string;
    title: string;
    author: string;
    label: string;
    date: string;
    warnings: string[] | null;
    episodes: { title: string; kind: string; characters: number }[];
  };
};

const endpoint = "/api/library/epub-imports";
const kinds = { body: "本文", frontmatter: "口絵・紹介", afterword: "あとがき", skip: "取り込まない" };

export function filenameFields(name: string) {
  const stem = name.replace(/\.epub$/i, "").trim();
  // A collection size or a publication date is not a volume number.
  if (/全\s*[0-9０-９一二三四五六七八九十百]+\s*巻|[0-9０-９]{4}[-_][0-9０-９]{1,2}(?:[-_][0-9０-９]{1,2})?$/.test(stem)) {
    return { title: stem, label: "" };
  }
  const match = stem.match(/(?:(?:第\s*)?([0-9０-９一二三四五六七八九十百.．]+|上|中|下)\s*巻|[（(【\[]([0-9０-９.．]+|上|中|下)[）)】\]]|(?:vol\.?\s*|[\s_-]+)([0-9０-９.．]+|上|中|下)$)/i);
  if (!match) return { title: stem, label: "" };
  const title = stem.replace(match[0], " ").replace(/\s+/g, " ").replace(/^[\s_-]+|[\s_-]+$/g, "").trim();
  return { title: title || stem, label: match[1] || match[2] || match[3] };
}

type PreviousImport = { series: string; siteWorkId: string };

export function suggestedDestination(
  book: Pick<Preview["book"], "series" | "title">,
  volumes: Pick<Volume, "series" | "siteWorkId">[],
  previous: PreviousImport | null,
  replacement?: string
) {
  const source = book.series.trim();
  if (source && source === previous?.series) {
    // A user may have renamed the series when saving the preceding book.
    return volumes.some((v) => v.siteWorkId === previous.siteWorkId) ? previous.siteWorkId : "";
  }
  const name = source || book.title.trim();
  return volumes.some((v) => v.series.trim() === name) ? "" : replacement ?? "";
}

function suggestedPosition(volumes: Volume[], date: string) {
  const next = date ? volumes.findIndex((v) => v.date && v.date > date) : -1;
  return next < 0 ? volumes.length + 1 : next + 1;
}

export function EpubImport({ onImported }: { onImported?: (count: number) => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [preview, setPreview] = useState<Preview>();
  const previous = useRef<PreviousImport | null>(null);
  const [remaining, setRemaining] = useState<File[]>([]);
  const [sourceName, setSourceName] = useState("");
  const [seriesName, setSeriesName] = useState("");
  const [destination, setDestination] = useState<"initial" | "editing" | "chosen">("initial");
  const choiceHeading = useRef<HTMLHeadingElement>(null);
  const [title, setTitle] = useState("");
  const [label, setLabel] = useState("");
  const [key, setKey] = useState("");
  const [replaceId, setReplaceId] = useState(0);
  const [position, setPosition] = useState(1);
  const [date, setDate] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(0);
  const [confirmation, setConfirmation] = useState("");
  const volumes = preview?.volumes.filter((v) => v.siteWorkId === key) ?? [];
  const replacement = volumes.find((v) => v.id === replaceId);
  const series = new Map(preview?.volumes.map((v) => [v.siteWorkId, v.series]));
  const book = preview?.book;
  const matches = Array.from(series).filter(([, name]) => name.trim() === seriesName.trim());
  const needsChoice = !key && destination !== "chosen" && matches.length > 0;
  const promptFirst = needsChoice && destination === "initial";
  useEffect(() => {
    if (promptFirst) choiceHeading.current?.focus();
  }, [promptFirst]);
  const fileFields = filenameFields(sourceName);

  function choose(id: string) {
    if (promptFirst && dialog.current) dialog.current.scrollTop = 0;
    setKey(id);
    setDestination("chosen");
    setConfirmation("");
    setError("");
    const rows = preview?.volumes.filter((v) => v.siteWorkId === id) ?? [];
    const same = preview?.volumes.filter((v) => book?.identifier && v.identifier === book.identifier) ?? [];
    setReplaceId(same.length === 1 && same[0].siteWorkId === id && same[0].title === book?.title ? same[0].id : 0);
    setPosition(suggestedPosition(rows, date));
  }

  async function load(files: File[]) {
    const [file, ...rest] = files;
    if (!file) return;
    if (dialog.current) dialog.current.scrollTop = 0;
    setRemaining(rest);
    setKey("");
    setConfirmation("");
    setError("");
    setPreview(undefined);
    setBusy("EPUB を解析中…");
    try {
      if (file.size > 200 * 1024 * 1024) throw new Error("200 MiB 以下の EPUB を選択してください。");
      const result = await requestJson<Preview>(endpoint, { method: "POST", body: file }, "EPUB を解析できません。");
      const day = result.book.date.match(/^\d{4}-\d{2}-\d{2}/)?.[0] ?? "";
      const matches = result.volumes.filter((v) => result.book.identifier && v.identifier === result.book.identifier);
      const match = matches.length === 1 && matches[0].title === result.book.title ? matches[0] : undefined;
      const original = result.volumes.find((v) => v.id === result.replacementVolumeId);
      if (result.replacementVolumeId && !original) throw new Error("登録済みの巻を確認できません。もう一度 EPUB を選択してください。");
      const selected = original?.siteWorkId ?? suggestedDestination(result.book, result.volumes, previous.current, match?.siteWorkId);
      setSourceName(file.name);
      setSeriesName(result.book.series.trim() || result.book.title);
      setDestination("initial");
      setTitle(original?.title ?? result.book.title);
      setLabel(original?.label ?? result.book.label);
      setReplaceId(original?.id ?? (match?.siteWorkId === selected ? match.id : 0));
      setKey(selected);
      setDate(original?.date ?? day);
      setPosition(
        suggestedPosition(
          result.volumes.filter((v) => v.siteWorkId === selected),
          day
        )
      );
      setPreview(result);
      dialog.current?.scrollTo(0, 0);
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy("");
    }
  }

  function close() {
    if (busy) return;
    if (preview) void apiFetch(`${endpoint}/${preview.importId}`, { method: "DELETE" }).catch(() => {});
    dialog.current?.close();
    setPreview(undefined);
    setConfirmation("");
    if (saved) onImported?.(saved);
    setSaved(0);
  }

  async function save(form: HTMLFormElement) {
    if (!preview || busy || needsChoice) return;
    const fields = new FormData(form);
    const commit = (confirm: boolean) =>
      mutateJson<{ siteWorkId: string }, unknown>(
        `${endpoint}/${preview.importId}/commit`,
        {
          siteWorkId: key,
          sourceName,
          series: key ? undefined : seriesName.trim(),
          label: fields.get("label"),
          title: fields.get("title"),
          date,
          volumeId: replacement?.id,
          revision: replacement?.revision,
          position: replacement ? volumes.indexOf(replacement) + 1 : position,
          order: volumes.map((v) => v.id),
          kinds: fields.getAll("kind"),
          confirm
        },
        "巻を保存できません。"
      );
    setBusy("保存中…");
    setError("");
    try {
      const result = await commit(Boolean(confirmation));
      setConfirmation("");
      if (remaining.length) {
        setSaved((n) => n + 1);
        previous.current = { series: preview.book.series.trim(), siteWorkId: result.siteWorkId };
        await load(remaining);
      } else {
        dialog.current?.close();
        setPreview(undefined);
        onImported?.(saved + 1);
        setSaved(0);
      }
    } catch (e) {
      if (e instanceof ApiResponseError && e.code === "EPUB_CONFIRM") {
        setConfirmation(e.message);
      } else {
        setConfirmation("");
        setError(e instanceof Error ? e.message : String(e));
      }
    } finally {
      setBusy("");
    }
  }

  const choice = needsChoice && preview && (
    <div className="epub-form epub-series-choice">
      <h3 ref={choiceHeading} tabIndex={-1}>
        <span aria-hidden="true">i</span>同名のシリーズがあります
      </h3>
      <p>「{seriesName.trim()}」に取り込みますか？</p>
      {matches.map(([id], index) => {
        const rows = preview.volumes.filter((v) => v.siteWorkId === id);
        return (
          <div className="epub-form" key={id}>
            <p>登録済み {rows.length} 冊 ・ 先頭の巻「{rows[0].title}」</p>
            <button type="button" className="btn btn--primary" onClick={() => choose(id)}>
              {matches.length > 1 ? `候補 ${index + 1} に取り込む` : "既存のシリーズに取り込む"}
            </button>
          </div>
        );
      })}
      <button type="button" className="btn" onClick={() => choose("")}>別のシリーズとして作成</button>
    </div>
  );

  return (
    <>
      <button
        className="btn btn--tonal"
        type="button"
        onClick={() => {
          setError("");
          previous.current = null;
          setRemaining([]);
          dialog.current?.showModal();
        }}
      >
        EPUB を取り込む
      </button>
      <dialog
        className="overlay overlay--dialog epub-dialog"
        aria-label="EPUB の取り込み"
        ref={dialog}
        onCancel={(e) => {
          e.preventDefault();
          close();
        }}
      >
        <form
          className="epub-form"
          onChange={() => setConfirmation("")}
          onSubmit={(e) => {
            e.preventDefault();
            void save(e.currentTarget);
          }}
        >
          <h2>EPUB の取り込み</h2>
          {!preview && !busy && (
            <label>
              リフロー型 EPUB（各 200 MiB まで）
              <input
                className="file-input"
                type="file"
                accept=".epub,application/epub+zip"
                multiple
                onChange={(e) => {
                  void load(Array.from(e.target.files ?? []));
                }}
              />
            </label>
          )}
          {promptFirst && <><p>{sourceName}</p>{choice}</>}
          {book && preview && !promptFirst && (
            <>
              <p>{sourceName}</p>
              <p>
                {book.author} ・ {book.episodes.length} 章{remaining.length ? ` ・ この後に ${remaining.length} 冊` : ""}
              </p>
              {!!preview.replacementVolumeId && replacement && (
                <div className="epub-form epub-series-choice" role="status">
                  <h3>取り込み済みの EPUB です</h3>
                  <p>「{replacement.series}」の「{[replacement.label, replacement.title].filter(Boolean).join(" ")}」を再解析できます。別の巻には登録できません。</p>
                </div>
              )}
              {preview.chapterMappingChanged && (
                <section className="epub-warnings" role="alert">
                  <h3>章の対応が変わっています</h3>
                  <p>差し替えると、栞・読書位置・メモが別の章を指す場合があります。前回の章の種別は引き継いでいません。「章の分割と種別」を確認してください。</p>
                </section>
              )}
              {book.warnings && book.warnings.length > 0 && (
                <section className="epub-warnings" aria-label="取り込み時の注意" role="status">
                  <h3><span aria-hidden="true">⚠</span> 一部の表示が原本と異なります</h3>
                  <ul>{book.warnings.slice(0, 2).map((warning) => <li key={warning}>{warning}</li>)}</ul>
                  {book.warnings.length > 2 && (
                    <details key={preview.importId}>
                      <summary>ほか {book.warnings.length - 2} 種類の注意点</summary>
                      <ul>{book.warnings.slice(2).map((warning) => <li key={warning}>{warning}</li>)}</ul>
                    </details>
                  )}
                  <p>このまま取り込めます。</p>
                </section>
              )}
              {!preview.replacementVolumeId && <label>
                取り込み先
                <select
                  value={key}
                  onChange={(e) => choose(e.target.value)}
                >
                  <option value="">{needsChoice ? "取り込み先を選択" : "新規シリーズ"}</option>
                  {Array.from(series, ([id, name]) => (
                    <option key={id} value={id}>
                      {name}
                    </option>
                  ))}
                </select>
              </label>}
              {key && !preview.replacementVolumeId && (
                <label>保存方法
                  <select value={replaceId} onChange={(e) => setReplaceId(Number(e.target.value))}>
                    <option value={0}>新しい巻を追加</option>
                    {volumes.map((v) => <option key={v.id} value={v.id}>{v.label} {v.title} を差し替え</option>)}
                  </select>
                </label>
              )}
              {replacement && !preview.replacementVolumeId && <p>「{replacement.label} {replacement.title}」を差し替えます。元の章番号で読書位置・栞・メモを引き継ぎます。</p>}
              {!key && (
                <label>
                  シリーズ名
                  <input required name="series" value={seriesName} onChange={(e) => {
                    setSeriesName(e.target.value);
                    setDestination("editing");
                  }} />
                </label>
              )}
              {!promptFirst && choice}
              <div className="epub-form">
                <p>巻の題名と番号を入力</p>
                <div className="epub-actions">
                  <button type="button" className="btn btn--tonal" onClick={() => {
                    setTitle(book.title);
                    setLabel(book.label);
                    setConfirmation("");
                  }}>EPUB 情報から</button>
                  <button type="button" className="btn btn--tonal" onClick={() => {
                    setTitle(fileFields.title);
                    setLabel(fileFields.label);
                    setConfirmation("");
                  }}>ファイル名から</button>
                </div>
              </div>
              <label>
                巻の題名
                <input required name="title" value={title} onChange={(e) => setTitle(e.target.value)} />
              </label>
              <label>
                巻番号・表示名
                <input name="label" value={label} onChange={(e) => setLabel(e.target.value)} placeholder="例　1.5、短編集" />
              </label>
              <label>
                発売日
                <input
                  type="date"
                  value={date}
                  onChange={(e) => {
                    setDate(e.target.value);
                    setPosition(suggestedPosition(volumes, e.target.value));
                  }}
                />
              </label>
              {key && !replacement && (
                <label>
                  発売順での位置
                  <select value={position} onChange={(e) => setPosition(Number(e.target.value))}>
                    {volumes.map((v, i) => (
                      <option key={v.id} value={i + 1}>
                        {v.label} {v.title} の前
                      </option>
                    ))}
                    <option value={volumes.length + 1}>末尾に追加</option>
                  </select>
                </label>
              )}
              {!replacement && position <= volumes.length && (
                <p>読書位置より前に挿入した巻は、未読でもネタバレ防止の判定で既読範囲に入ります。</p>
              )}
              <details open>
                <summary>章の分割と種別</summary>
                {book.episodes.map((ep, i) => (
                  // biome-ignore lint/suspicious/noArrayIndexKey: 確定前の章は巻内の連番で識別し、プレビュー中に並べ替えない。
                  <label className="epub-episode" key={`${i + 1}-${ep.title}`}>
                    <span>
                      {i + 1}. {ep.title}（{ep.characters} 字）
                    </span>
                    <select name="kind" defaultValue={ep.kind}>
                      {Object.entries(kinds).map(([value, label]) => (
                        <option key={value} value={value}>
                          {label}
                        </option>
                      ))}
                    </select>
                  </label>
                ))}
              </details>
            </>
          )}
          {!promptFirst && <p>
            元の EPUB もサーバーに保存します。取り込み時に AI は使用しません。AI
            機能を使うと本文や抜粋が外部サービスに送信される場合があります。
          </p>}
          {busy && <p role="status">{busy}</p>}
          <div className="epub-footer">
            {needsChoice && !promptFirst && <p role="status">同名シリーズの取り込み先を選んでください。</p>}
            {error && <p role="alert">{error}</p>}
            {confirmation && <p role="alert">{confirmation}</p>}
            <div className="epub-actions">
              <button className="btn" type="button" disabled={!!busy} onClick={close}>
                閉じる
              </button>
              {((error && !preview) || !!preview?.replacementVolumeId) && remaining.length > 0 && (
                <button className="btn" type="button" disabled={!!busy} onClick={async () => {
                  if (preview) {
                    setBusy("次のファイルを準備中…");
                    await apiFetch(`${endpoint}/${preview.importId}`, { method: "DELETE" }).catch(() => {});
                  }
                  await load(remaining);
                }}>
                  次のファイルへ
                </button>
              )}
              {confirmation && !replacement && (
                <button className="btn" type="button" disabled={!!busy} onClick={() => {
                  setPosition(volumes.length + 1);
                  setConfirmation("");
                }}>末尾を選ぶ</button>
              )}
              {preview && !promptFirst && (
                <button className="btn btn--primary" type="submit" disabled={!!busy || needsChoice}>
                  {replacement ? (confirmation ? "差し替えを確定" : "差し替えを確認") : (confirmation ? "挿入を確定" : "この巻を保存")}
                </button>
              )}
            </div>
          </div>
        </form>
      </dialog>
    </>
  );
}
