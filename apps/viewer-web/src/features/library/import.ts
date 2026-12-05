import { parseDocument } from "yaml";
import { apiFetch, readApiResponse } from "../../api/http";
import type { LibraryExportDocument } from "./export";

const LIBRARY_IMPORT_MAX_MIB = 4;
export const MAX_LIBRARY_IMPORT_BYTES = LIBRARY_IMPORT_MAX_MIB * 1024 * 1024;
export const LIBRARY_IMPORT_FILE_TOO_LARGE = `読み込みファイルは ${LIBRARY_IMPORT_MAX_MIB} MiB 以下にしてください。`;

export type LibraryImportResult = {
  dryRun: boolean;
  novelsMatched: number;
  novelsSkipped: number;
  readingStatesApplied: number;
  readingStatesSkipped: number;
  bookmarksApplied: number;
  bookmarksSkipped: number;
  warnings: string[];
};

export function parseLibraryImportYaml(source: string): unknown {
  if (new Blob([source]).size > MAX_LIBRARY_IMPORT_BYTES) {
    throw new Error(LIBRARY_IMPORT_FILE_TOO_LARGE);
  }
  const document = parseDocument(source, { strict: true, uniqueKeys: true });
  if (document.errors.length > 0) {
    throw new Error("YAMLを読み取れませんでした。");
  }
  return document.toJS({ maxAliasCount: 0 }) as LibraryExportDocument;
}

export async function importLibraryDocument(document: unknown, dryRun: boolean): Promise<LibraryImportResult> {
  const body = JSON.stringify({ dryRun, document });
  // Reserve the extra byte used by `false` when the user applies the import.
  const maxBodyBytes = dryRun ? MAX_LIBRARY_IMPORT_BYTES - 1 : MAX_LIBRARY_IMPORT_BYTES;
  if (new Blob([body]).size > maxBodyBytes) {
    throw new Error(`読み込み用のデータは ${LIBRARY_IMPORT_MAX_MIB} MiB 以下にしてください。`);
  }
  const response = await apiFetch("/api/library/import", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body
  });
  if (response.status === 413) {
    throw new Error("読み込み用のデータがサーバーの容量上限を超えています。");
  }
  return readApiResponse<LibraryImportResult>(response, "ライブラリの読み込みに失敗しました。");
}

export function formatLibraryImportSummary(result: LibraryImportResult): string {
  const stateSummary = `既読 ${result.readingStatesApplied}件、栞 ${result.bookmarksApplied}件`;
  const skipped = result.readingStatesSkipped + result.bookmarksSkipped + result.novelsSkipped;
  return `${result.novelsMatched}作品を照合しました。${stateSummary}を復元します。スキップ ${skipped}件、警告 ${result.warnings.length}件。`;
}
