// @vitest-environment jsdom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { UiGallery } from "../src/dev/UiGallery";

let root: Root;

beforeEach(() => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  root = createRoot(document.body.appendChild(document.createElement("div")));
  act(() => root.render(<UiGallery />));
});

afterEach(() => {
  act(() => root.unmount());
  document.body.replaceChildren();
  delete document.documentElement.dataset.theme;
  vi.unstubAllGlobals();
});

function select(selector: string, value: string) {
  const field = document.querySelector<HTMLSelectElement>(selector);
  if (!field) throw new Error(selector);
  field.value = value;
  act(() => { field.dispatchEvent(new Event("change", { bubbles: true })); });
}

it("矢印でタブを循環しても選択は変えず、確定すると対応する内容を表示する", () => {
  const tabs = document.querySelectorAll<HTMLButtonElement>('[role="tab"]');
  const panel = document.querySelector('[role="tabpanel"]');
  act(() => tabs[0].focus());
  act(() => { tabs[0].dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true })); });
  expect(document.activeElement).toBe(tabs[2]);
  expect(panel?.textContent).toBe("人物一覧");
  act(() => tabs[2].click());
  expect(panel?.textContent).toBe("作品の地図");
  expect(panel?.getAttribute("aria-labelledby")).toBe(tabs[2].id);
});

it("未読だけを最新話から並べ、既読に切り替えても順序を保つ", () => {
  const rows = () => Array.from(document.querySelectorAll("#inputs li"), (li) => li.textContent);
  expect(rows()).toHaveLength(24);
  act(() => document.querySelector<HTMLInputElement>('input[value="unread"]')?.click());
  select("#inputs select", "descending");
  expect(rows()).toHaveLength(12);
  expect(rows()[0]).toBe("第24話未読");
  act(() => document.querySelector<HTMLInputElement>('input[value="read"]')?.click());
  expect(rows()[0]).toBe("第12話既読");
  expect(rows().at(-1)).toBe("第1話既読");
});

it("選択解除でファイル欄にフォーカスを戻す", () => {
  const file = document.querySelector<HTMLInputElement>('input[type="file"]');
  if (!file) throw new Error("ファイル欄が見つかりません");
  Object.defineProperty(file, "files", { value: [new File([], "sample.txt")] });
  act(() => { file.dispatchEvent(new Event("change", { bubbles: true })); });
  const clear = document.querySelector<HTMLButtonElement>("#inputs button");
  expect(clear?.textContent).toBe("選択を解除");
  act(() => clear?.click());
  expect(document.activeElement).toBe(file);
  expect(clear?.isConnected).toBe(false);
});

it("テーマと状態を切り替え、進捗を非表示にできる", () => {
  select("header select", "midnight");
  expect(document.documentElement.dataset.theme).toBe("midnight");
  const failed = Array.from(document.querySelectorAll<HTMLButtonElement>(".filter-chip")).find((button) => button.textContent === "失敗");
  act(() => failed?.click());
  expect(document.querySelectorAll(".tag")).toHaveLength(1);
  expect(document.querySelector(".progress")?.getAttribute("data-tone")).toBe("danger");
  act(() => document.querySelector<HTMLInputElement>('[role="switch"]')?.click());
  expect(document.querySelector(".progress")).toBeNull();
});
