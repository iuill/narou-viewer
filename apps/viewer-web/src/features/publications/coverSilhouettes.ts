const palettes = {
  cascade: ["#123663", "#061535", "#307db2", "#83dafa", "#eefcff"],
  pines: ["#143433", "#27534c", "#528778", "#9cbdaa", "#fff0bf"],
  town: ["#351c36", "#682d44", "#ab4342", "#ec794f", "#ffda90"],
  sail: ["#0f1a36", "#203860", "#365e94", "#72a7bf", "#fff1c9"]
};

export function drawSilhouette(ctx: CanvasRenderingContext2D, scene: keyof typeof palettes) {
  const [ink, dark, mid, light, cream] = palettes[scene];
  function shape(color: string, path: string) {
    ctx.fillStyle = color;
    ctx.fill(new Path2D(path));
  }

  ctx.fillStyle = dark;
  ctx.fillRect(0, 0, 640, 960);
  if (scene === "cascade") {
    // Stagger the strands and keep the title area clear.
    shape(ink, "M360 0 Q655 82 612 334 C555 646 69 561 83 960 H0 V774 C110 551 540 589 556 304 Q571 96 360 0");
    shape(mid, "M458 0 C872 350 344 550 162 707 C385 539 793 348 458 0");
    shape(light, "M486 0 C840 388 245 525 92 782 C181 565 830 399 486 0");
    shape(cream, "M562 0 C802 411 211 563 56 833 C172 584 779 389 562 0");
    shape(light, "M565 405 C475 618 65 655 58 960 H40 C42 657 461 602 565 405");
    shape(mid, "M437 558 C230 704 56 694 152 960 H104 C50 715 258 687 437 558");
    for (let i = 0; i < 60; i++) {
      const y = (i * 173) % 960;
      const x = 324 - 250 * Math.tanh((y - 542) / 220) + 104 * Math.sin(i * 7);
      ctx.fillStyle = i % 3 ? light : cream;
      ctx.beginPath();
      ctx.arc(x, y, 2 + i % 6, 0, Math.PI * 2);
      ctx.fill();
    }
    return;
  }
  if (scene === "sail") {
    shape(light, "M0 702 Q120 640 260 690 T640 674 V960 H0Z");
    shape(cream, "M314 512 L314 676 Q243 666 177 684 Q263 618 314 512 M330 556 Q360 620 433 679 Q388 664 330 675Z");
    shape(ink, "M319 493 H325 V700 H319Z M151 690 Q300 717 468 684 L421 731 H208Z");
    shape(cream, "M326 493 L382 506 L326 518Z");
    shape(mid, "M0 695 C190 665 240 782 434 711 Q555 669 640 720 V960 H0Z");
    shape(dark, "M0 804 Q134 678 320 754 T640 747 V960 H0Z");
    shape(ink, "M0 778 Q162 837 328 782 T640 815 V960 H0Z");
    return;
  }

  ctx.fillStyle = cream;
  ctx.beginPath();
  ctx.arc(320, 641, 109, 0, Math.PI * 2);
  ctx.fill();
  if (scene === "pines") {
    shape(light, "M0 559 Q184 563 320 688 Q475 580 640 603 V960 H0Z");
    shape(mid, "M0 610 Q150 629 345 754 L640 635 V960 H0Z");
    for (let i = 0; i < 19; i++) {
      const x = i * 36;
      const y = 727 - Math.abs(320 - x) * 0.55 + 36 * Math.sin(i * 4);
      shape(i % 2 ? dark : ink, `M${x} ${y} l-23 82 12 -5 -25 61 16 -5 -28 79 h96 l-28 -79 16 5 -25 -61 12 5Z`);
    }
    shape(ink, "M0 693 Q182 735 320 790 Q460 762 640 697 V960 H0Z");
  } else {
    shape(light, "M0 608 H88 V575 H125 V654 H420 V623 H513 V592 H560 V642 H640 V960 H0Z");
    shape(mid, "M0 654 L98 606 217 691 320 648 439 698 575 628 640 670 V960 H0Z");
    shape(ink, "M355 760 V604 H340 L381 519 422 604 H407 V760Z");
    ctx.fillStyle = cream;
    ctx.fillRect(374, 613, 14, 35);
    for (let i = 0; i < 8; i++) {
      const x = i * 87;
      const y = 718 + 41 * Math.sin(i * 2);
      shape(ink, `M${x - 50} ${y} l50 -40 50 40 V960 H${x - 50}Z`);
      ctx.fillStyle = cream;
      ctx.fillRect(x - 20, y + 4, 11, 17);
      ctx.fillRect(x + 5, y + 4, 11, 17);
    }
  }
}
