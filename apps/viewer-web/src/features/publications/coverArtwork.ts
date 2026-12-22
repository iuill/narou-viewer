import castle from "./backgrounds/castle.webp";
import forest from "./backgrounds/forest.webp";
import library from "./backgrounds/library.webp";
import orbit from "./backgrounds/orbit.webp";
import sea from "./backgrounds/sea.webp";

import { drawSilhouette } from "./coverSilhouettes";

const illustrations = { forest, orbit, sea, castle, library };

export const silhouettes = { mountains: "夕暮れの山", pines: "霧の森", town: "夕映えの街", sail: "帆船と海", cascade: "光のしずく" };
export const backgrounds = { sea: "月夜の海", orbit: "星の軌道", forest: "森の遺跡", castle: "雲上の城", library: "古い図書館" };
export const layouts = { split: "上下に分ける", left: "左揃え", band: "中央の帯", vertical: "縦書き" };
export type CoverTemplate = { background: keyof typeof backgrounds | keyof typeof silhouettes; layout: keyof typeof layouts };
export const defaultTemplate: CoverTemplate = { background: "mountains", layout: "split" };

export const initialLettering = { size: 100, titleOffset: 0, authorOffset: 0 };
export type Lettering = typeof initialLettering & { title: string };

export async function coverBackground(title: string, author: string, art: Blob | undefined, template: CoverTemplate) {
  const canvas = document.createElement("canvas");
  canvas.width = 640;
  canvas.height = 960;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("表紙を描画できませんでした。");
  const seed = Array.from(title).reduce((sum, char) => (sum * 31 + char.charCodeAt(0)) >>> 0, 0);
  if (art) {
    const bitmap = await createImageBitmap(art);
    const scale = Math.max(640 / bitmap.width, 960 / bitmap.height);
    const w = bitmap.width * scale;
    const h = bitmap.height * scale;
    ctx.drawImage(bitmap, (640 - w) / 2, (960 - h) / 2, w, h);
    bitmap.close();
    const veil = ctx.createLinearGradient(0, 0, 0, 960);
    veil.addColorStop(0, "#080f22cc");
    veil.addColorStop(0.45, "#080f2299");
    veil.addColorStop(0.7, "#080f2200");
    veil.addColorStop(1, "#080f22de");
    ctx.fillStyle = veil;
    ctx.fillRect(0, 0, 640, 960);
  } else if (template.background === "pines" || template.background === "town" ||
    template.background === "sail" || template.background === "cascade") {
    drawSilhouette(ctx, template.background);
  } else if (template.background !== "mountains") {
    const illustration = new Image();
    illustration.src = illustrations[template.background];
    await illustration.decode();
    ctx.drawImage(illustration, 0, 0, canvas.width, canvas.height);
    if (template.background === "castle") {
      const sky = ctx.createLinearGradient(0, 0, 0, 600);
      sky.addColorStop(0, "#051a4480");
      sky.addColorStop(0.68, "#051a4480");
      sky.addColorStop(1, "#051a4400");
      ctx.fillStyle = sky;
      ctx.fillRect(0, 0, 640, 600);
    }
    if (template.layout === "split" && author) {
      const shade = ctx.createLinearGradient(0, 780, 0, 940);
      shade.addColorStop(0, "#04082100");
      shade.addColorStop(0.6, "#040821bc");
      ctx.fillStyle = shade;
      ctx.fillRect(0, 780, 640, 180);
    }
  } else {
    const hue = [215, 168, 252, 345, 187][seed % 5];
    const gradient = ctx.createLinearGradient(0, 0, 0, 960);
    gradient.addColorStop(0, `hsl(${hue} 52% 11%)`);
    gradient.addColorStop(0.7, `hsl(${hue} 42% 44%)`);
    gradient.addColorStop(1, "#efbe84");
    ctx.fillStyle = gradient;
    ctx.fillRect(0, 0, 640, 960);
    ctx.fillStyle = "#ffebba";
    for (let i = 1; i <= 90; i++) {
      const x = (seed + i * 229) % 640;
      const y = (i * i * 43 + seed) % 710;
      ctx.fillRect(x, y, i % 4, i % 4);
    }
    ctx.beginPath();
    ctx.arc(320, 638, 114, 0, 2 * Math.PI);
    ctx.fill();
    for (let layer = 0; layer < 4; layer++) {
      ctx.fillStyle = `hsl(${hue} 42% ${32 - layer * 7}%)`;
      ctx.beginPath();
      ctx.moveTo(0, 960);
      for (let x = 0; x <= 640; x += 10) {
        ctx.lineTo(x, 654 + layer * 53 + 45 * Math.sin(x / 96 + layer * 2) + 9 * Math.sin(x / 26 + layer));
      }
      ctx.lineTo(640, 960);
      ctx.fill();
    }
  }
  ctx.strokeStyle = "#ffe1a0";
  ctx.lineWidth = 3;
  ctx.strokeRect(24, 24, 592, 912);
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  if (!art && template.background === "mountains") {
    ctx.fillStyle = "#fff5dc";
    ctx.font = "36px serif";
    ctx.fillText("✦", 320, 85);
  }
  return canvas;
}

export function drawCover(canvas: HTMLCanvasElement, background: HTMLCanvasElement, text: Lettering, author: string, layout: CoverTemplate["layout"], ai: boolean) {
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("表紙を描画できませんでした。");
  ctx.save();
  ctx.drawImage(background, 0, 0);
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  if (layout === "vertical") drawVertical(ctx, text, author);
  else drawHorizontal(ctx, text, author, layout, ai);
  ctx.restore();
}

export function coverPNG(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => canvas.toBlob(
    (blob) => blob ? resolve(blob) : reject(new Error("表紙を作成できませんでした。")), "image/png"
  ));
}

function position(base: number, offset: number, halfHeight: number) {
  return Math.min(912 - halfHeight, Math.max(48 + halfHeight, base + offset * 9.6));
}

function drawVertical(ctx: CanvasRenderingContext2D, text: Lettering, author: string) {
  function columns(value: string, right: number, bottom: boolean, width: number, maxSize: number, offset: number) {
    const paragraphs = value.trim().split(/\r?\n/).map(line => Array.from(line.trim().replace(/\s+/g, " ")));
    if (!value.trim()) return;
    let size = maxSize;
    let scaled = bottom;
    let lines: string[][] = [];
    for (;;) {
      const rows = Math.floor(730 / size);
      lines = [];
      for (const chars of paragraphs) {
        for (let i = 0; i < Math.max(chars.length, 1); i += rows) lines.push(chars.slice(i, i + rows));
      }
      if (lines.length * size * 1.2 <= width || size <= 24) {
        if (scaled) break;
        size = Math.max(18, Math.round(size * text.size / 100));
        scaled = true;
      } else size -= 2;
    }
    const limit = Math.floor(width / (size * 1.2));
    if (lines.length > limit) {
      lines.length = limit;
      lines[limit - 1].splice(-1, 1, "…");
    }
    const height = Math.max(...lines.map(line => line.length)) * size;
    const top = position(bottom ? 885 - height / 2 : 122 + height / 2, offset, height / 2) - height / 2;
    const span = lines.length * size * 1.2;
    ctx.fillStyle = "#080f24a8";
    ctx.fillRect(right - span - 6, top - 16, span + 12, height + 32);
    ctx.fillStyle = "#fff5dc";
    ctx.font = `bold ${size * 0.9}px serif`;
    for (const [column, line] of lines.entries()) {
      for (const [i, char] of line.entries()) {
        ctx.save();
        ctx.translate(right - (column + 0.5) * size * 1.2, top + (i + 0.5) * size);
        if ("、。，．".includes(char)) ctx.translate(size * 0.53, -size * 0.53);
        if ("ー…―〜（）「」『』【】《》".includes(char)) ctx.rotate(Math.PI / 2);
        ctx.fillText(char, 0, 0, size);
        ctx.restore();
      }
    }
  }
  columns(text.title, 585, false, 390, 76, text.titleOffset);
  columns(author, 160, true, 105, 40, text.authorOffset);
}

function drawHorizontal(ctx: CanvasRenderingContext2D, text: Lettering, author: string, layout: CoverTemplate["layout"], ai: boolean) {
  const chars = Array.from(text.title.trim().replace(/[^\S\n]+/g, " "));
  const compact = ai && layout === "split";
  const requestedLines = text.title.trim().split("\n").length;
  let lines: string[] = [];
  let size = 84;
  let scaled = false;
  for (;;) {
    ctx.font = `bold ${size}px serif`;
    lines = [""];
    for (const char of chars) {
      if (char === "\n") {
        lines.push("");
        continue;
      }
      if (ctx.measureText(lines[lines.length - 1] + char).width > 520) lines.push("");
      lines[lines.length - 1] += char;
    }
    const height = lines.length * size * 1.25;
    if (scaled) {
      if (height <= 760 || size <= 24) break;
      size -= 2;
    } else if (size <= 24 || (height <= (compact ? 276 : 380) && (requestedLines === 1 || lines.length <= requestedLines))) {
      size = Math.max(18, Math.round(size * text.size / 100));
      scaled = true;
    } else size -= 2;
  }
  if (lines.length > 11) lines = [...lines.slice(0, 10), `${Array.from(lines[10]).slice(0, -1).join("")}…`];
  const x = layout === "left" ? 60 : 320;
  const height = lines.length * size * 1.25;
  const bandCenter = Math.max(355, height / 2 + 154);
  const base = layout === "band" ? bandCenter - (author ? 40 : 0) : layout === "left" ? 133 + height / 2 : compact ? 193 : 308;
  const titleY = position(base, text.titleOffset, height / 2);
  const authorY = position(layout === "split" ? 867 : base + height / 2 + 44, text.authorOffset, 24);
  if (layout === "band") {
    ctx.fillStyle = "#090f24db";
    const top = Math.max(26, titleY - height / 2 - 30);
    const bottom = Math.min(934, titleY + height / 2 + 30);
    ctx.fillRect(26, top, 588, bottom - top);
    if (author) ctx.fillRect(26, authorY - 30, 588, 60);
  }
  ctx.textAlign = layout === "left" ? "left" : "center";
  ctx.fillStyle = "#fff5dc";
  ctx.shadowColor = "#071325";
  ctx.shadowBlur = 10;
  lines.forEach((line, i) => { ctx.fillText(line, x, titleY + (i - (lines.length - 1) / 2) * size * 1.25, 520); });
  ctx.font = "bold 38px serif";
  ctx.fillText(author, x, authorY, 510);
}
