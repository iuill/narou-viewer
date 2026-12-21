import { useRef, useState } from "react";
import { apiFetch, mutateJson, requestJson } from "../../api/http";
import { ApiResponseError } from "../../api/errors";

type Volume = { ID: number; SiteWorkID: string; Series: string; Label: string; Title: string; Date: string };
type Preview = {
  importId: string;
  volumes: Volume[];
  book: {
    Series: string;
    Title: string;
    Author: string;
    Label: string;
    Date: string;
    Warnings: string[] | null;
    Episodes: { Title: string; Kind: string; Characters: number }[];
  };
};

const endpoint = "/api/library/epub-imports";
const kinds = { body: "本文", frontmatter: "口絵・紹介", afterword: "あとがき", skip: "取り込まない" };

function suggestedPosition(volumes: Volume[], date: string) {
  const next = date ? volumes.findIndex((v) => v.Date && v.Date > date) : -1;
  return next < 0 ? volumes.length + 1 : next + 1;
}

export function EpubImport() {
  const dialog = useRef<HTMLDialogElement>(null);
  const [preview, setPreview] = useState<Preview>();
  const [remaining, setRemaining] = useState<File[]>([]);
  const [key, setKey] = useState("");
  const [position, setPosition] = useState(1);
  const [date, setDate] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(0);
  const volumes = preview?.volumes.filter((v) => v.SiteWorkID === key) ?? [];
  const series = new Map(preview?.volumes.map((v) => [v.SiteWorkID, v.Series]));
  const book = preview?.book;

  async function load(files: File[], previous = "") {
    const [file, ...rest] = files;
    if (!file) return;
    setRemaining(rest);
    setError("");
    setPreview(undefined);
    setBusy("EPUB を解析中…");
    try {
      if (file.size > 200 * 1024 * 1024) throw new Error("200 MiB 以下の EPUB を選択してください。");
      const result = await requestJson<Preview>(endpoint, { method: "POST", body: file }, "EPUB を解析できません。");
      const day = result.book.Date.match(/^\d{4}-\d{2}-\d{2}/)?.[0] ?? "";
      const selected =
        result.volumes.find((v) => v.Series === result.book.Series)?.SiteWorkID ?? (result.book.Series ? "" : previous);
      setKey(selected);
      setDate(day);
      setPosition(
        suggestedPosition(
          result.volumes.filter((v) => v.SiteWorkID === selected),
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
    if (saved) window.location.reload();
  }

  async function save(form: HTMLFormElement) {
    if (!preview || busy) return;
    const fields = new FormData(form);
    const commit = (confirm: boolean) =>
      mutateJson<{ siteWorkId: string }, unknown>(
        `${endpoint}/${preview.importId}/commit`,
        {
          SiteWorkID: key,
          Series: fields.get("series"),
          Label: fields.get("label"),
          Title: fields.get("title"),
          Date: date,
          Position: position,
          Order: volumes.map((v) => v.ID),
          Kinds: fields.getAll("kind"),
          Confirm: confirm
        },
        "巻を保存できません。"
      );
    setBusy("保存中…");
    setError("");
    try {
      const result = await commit(false).catch((e) => {
        if (e instanceof ApiResponseError && e.code === "EPUB_CONFIRM") {
          if (window.confirm(e.message + " キャンセルすると末尾を選択します。")) return commit(true);
          setPosition(volumes.length + 1);
          throw new Error("挿入を中止しました。末尾に追加する場合は保存してください。");
        }
        throw e;
      });
      setSaved((n) => n + 1);
      if (remaining.length) await load(remaining, result.siteWorkId);
      else window.location.reload();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy("");
    }
  }

  return (
    <>
      <button
        className="btn btn--tonal"
        type="button"
        onClick={() => {
          setError("");
          setRemaining([]);
          dialog.current?.showModal();
        }}
      >
        EPUB を取り込む
      </button>
      <dialog
        className="epub-dialog"
        aria-label="EPUB の取り込み"
        ref={dialog}
        onCancel={(e) => {
          e.preventDefault();
          close();
        }}
      >
        <form
          className="epub-form"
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
                type="file"
                accept=".epub,application/epub+zip"
                multiple
                onChange={(e) => {
                  void load(Array.from(e.target.files ?? []));
                }}
              />
            </label>
          )}
          {book && preview && (
            <>
              <p>
                {book.Author} ・ {book.Episodes.length} 章{remaining.length ? ` ・ この後に ${remaining.length} 冊` : ""}
              </p>
              {book.Warnings?.map((warning) => (
                <p key={warning}>{warning}</p>
              ))}
              <label>
                取り込み先
                <select
                  value={key}
                  onChange={(e) => {
                    setKey(e.target.value);
                    setPosition(
                      suggestedPosition(
                        preview.volumes.filter((v) => v.SiteWorkID === e.target.value),
                        date
                      )
                    );
                  }}
                >
                  <option value="">新規シリーズ</option>
                  {Array.from(series, ([id, name]) => (
                    <option key={id} value={id}>
                      {name}
                    </option>
                  ))}
                </select>
              </label>
              {!key && (
                <label>
                  シリーズ名
                  <input required name="series" defaultValue={book.Series || book.Title} />
                </label>
              )}
              <label>
                巻の題名
                <input required name="title" defaultValue={book.Title} />
              </label>
              <label>
                巻番号・表示名
                <input name="label" defaultValue={book.Label} placeholder="例　1.5、短編集" />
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
              {key && (
                <label>
                  発売順での位置
                  <select value={position} onChange={(e) => setPosition(Number(e.target.value))}>
                    {volumes.map((v, i) => (
                      <option key={v.ID} value={i + 1}>
                        {v.Label} {v.Title} の前
                      </option>
                    ))}
                    <option value={volumes.length + 1}>末尾に追加</option>
                  </select>
                </label>
              )}
              {position <= volumes.length && (
                <p>読書位置より前に挿入した巻は、未読でもネタバレ防止の判定で既読範囲に入ります。</p>
              )}
              <details open>
                <summary>章の分割と種別</summary>
                {book.Episodes.map((ep, i) => (
                  // biome-ignore lint/suspicious/noArrayIndexKey: 確定前の章は巻内の連番で識別し、プレビュー中に並べ替えない。
                  <label className="epub-episode" key={`${i + 1}-${ep.Title}`}>
                    <span>
                      {i + 1}. {ep.Title}（{ep.Characters} 字）
                    </span>
                    <select name="kind" defaultValue={ep.Kind}>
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
          <p>
            元の EPUB もサーバーに保存します。取り込み時に AI は使用しません。AI
            機能を使うと本文や抜粋が外部サービスに送信される場合があります。
          </p>
          {busy && <p role="status">{busy}</p>}
          <div className="epub-footer">
            {error && <p role="alert">{error}</p>}
            <div className="epub-actions">
              <button className="btn" type="button" disabled={!!busy} onClick={close}>
                閉じる
              </button>
              {preview && (
                <button className="btn btn--primary" type="submit" disabled={!!busy}>
                  この巻を保存
                </button>
              )}
            </div>
          </div>
        </form>
      </dialog>
    </>
  );
}
