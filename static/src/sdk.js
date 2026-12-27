// The bot web SDK: interactive bot components rendered from inert message
// markup. It is a separate bundle (static/dist/sdk.js) included with the page
// by head.html so ghost.js stays free of chart code and future bot components
// get their own bundle.
//
// A .bot-chart container carries its data in the data-chart attribute as JSON;
// labels and values are drawn as SVG text, never interpreted as HTML. Invalid
// payloads leave the fallback content intact.
(() => {
  const NS = "http://www.w3.org/2000/svg";
  const PALETTE = ["#f97316", "#38bdf8", "#a78bfa", "#22c55e"];
  const W = 320;
  const H = 160;
  const PAD = { left: 30, right: 8, top: 8, bottom: 20 };
  const AXIS_FONT = 7;
  const MAX = { attr: 16384, labels: 32, series: 4, text: 32, unit: 8, value: 1e6 };
  const CONTROL = /[\u0000-\u001f\u007f]/;

  const text = (value, max) =>
    typeof value === "string" && value.length > 0 && [...value].length <= max && !CONTROL.test(value);
  const finite = (value) =>
    typeof value === "number" && Number.isFinite(value) && Math.abs(value) <= MAX.value;

  // parseSpec validates the data-chart JSON against the fixed line chart
  // schema; anything outside the limits returns null and keeps the fallback.
  function parseSpec(raw) {
    if (typeof raw !== "string" || raw.length === 0 || raw.length > MAX.attr) return null;
    let data;
    try {
      data = JSON.parse(raw);
    } catch {
      return null;
    }
    if (!data || typeof data !== "object" || data.type !== "line") return null;
    if (!Array.isArray(data.labels) || data.labels.length < 1 || data.labels.length > MAX.labels) return null;
    if (!data.labels.every((label) => text(label, MAX.text))) return null;
    if (!Array.isArray(data.series) || data.series.length < 1 || data.series.length > MAX.series) return null;
    const series = [];
    for (const item of data.series) {
      if (!item || typeof item !== "object" || !text(item.label, MAX.text)) return null;
      if (!Array.isArray(item.values) || item.values.length !== data.labels.length || !item.values.every(finite)) {
        return null;
      }
      series.push({ label: item.label, values: item.values });
    }
    let unit = "";
    if (data.unit !== undefined) {
      if (typeof data.unit !== "string" || [...data.unit].length > MAX.unit || CONTROL.test(data.unit)) return null;
      unit = data.unit;
    }
    return { labels: data.labels, series, unit };
  }

  function el(name, attrs, parent) {
    const node = document.createElementNS(NS, name);
    for (const [key, value] of Object.entries(attrs || {})) node.setAttribute(key, String(value));
    if (parent) parent.appendChild(node);
    return node;
  }

  const fmt = (value) => {
    const rounded = Math.round(value * 10) / 10;
    return Object.is(rounded, -0) ? "0" : String(rounded);
  };

  // niceStep rounds a raw tick interval up to 1, 2 or 5 times a power of ten,
  // so axis labels stay round numbers (0°, 5°, 10° instead of 3.6°).
  const niceStep = (raw) => {
    const mag = 10 ** Math.floor(Math.log10(raw || 1));
    const norm = raw / mag;
    return (norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 5 ? 5 : 10) * mag;
  };

  function renderChart(container) {
    if (container.dataset.botChartReady === "1") return;
    const spec = parseSpec(container.dataset.chart || "");
    if (!spec) return;

    const values = spec.series.flatMap((s) => s.values);
    let min = Math.min(...values);
    let max = Math.max(...values);
    if (min === max) {
      min -= 1;
      max += 1;
    }
    const stepValue = niceStep((max - min) / 3);
    min = Math.floor(min / stepValue) * stepValue;
    max = Math.ceil(max / stepValue) * stepValue;
    const ticks = Math.round((max - min) / stepValue);
    const plotW = W - PAD.left - PAD.right;
    const plotH = H - PAD.top - PAD.bottom;
    const xAt = (i) =>
      spec.labels.length === 1 ? PAD.left + plotW / 2 : PAD.left + (plotW * i) / (spec.labels.length - 1);
    const yAt = (v) => PAD.top + plotH * (1 - (v - min) / (max - min));

    container.textContent = "";
    const legend = document.createElement("div");
    legend.className = "bot-chart-legend";
    for (const [i, s] of spec.series.entries()) {
      const item = document.createElement("span");
      const dot = document.createElement("i");
      dot.style.background = PALETTE[i % PALETTE.length];
      item.append(dot, document.createTextNode(s.label));
      legend.appendChild(item);
    }
    container.appendChild(legend);

    const svg = el(
      "svg",
      {
        viewBox: `0 0 ${W} ${H}`,
        role: "img",
        "aria-label": spec.series.map((s) => s.label).join(" / "),
      },
      container,
    );

    for (let t = 0; t <= ticks; t++) {
      const value = min + stepValue * t;
      const y = yAt(value);
      el("line", { x1: PAD.left, x2: W - PAD.right, y1: y, y2: y, stroke: "rgba(148,163,184,0.16)" }, svg);
      const label = el(
        "text",
        {
          x: PAD.left - 5,
          y: y + 3,
          "text-anchor": "end",
          fill: "#94a3b8",
          "font-size": AXIS_FONT,
          "font-family": "monospace",
        },
        svg,
      );
      label.textContent = fmt(value) + spec.unit;
    }

    const step = Math.ceil(spec.labels.length / 8);
    for (const [i, name] of spec.labels.entries()) {
      if (i % step !== 0 && i !== spec.labels.length - 1) continue;
      const label = el(
        "text",
        {
          x: xAt(i),
          y: H - 6,
          "text-anchor": "middle",
          fill: "#94a3b8",
          "font-size": AXIS_FONT,
          "font-family": "monospace",
        },
        svg,
      );
      label.textContent = name;
    }

    for (const [si, s] of spec.series.entries()) {
      const color = PALETTE[si % PALETTE.length];
      const points = s.values.map((v, i) => [xAt(i), yAt(v)]);
      el(
        "path",
        {
          d: "M" + points.map((p) => `${p[0]} ${p[1]}`).join(" L"),
          fill: "none",
          stroke: color,
          "stroke-width": 2,
          "stroke-linejoin": "round",
          "stroke-linecap": "round",
        },
        svg,
      );
      for (const [x, y] of points) el("circle", { cx: x, cy: y, r: 2.6, fill: color }, svg);
    }

    const cursor = el("g", { visibility: "hidden" }, svg);
    const vline = el(
      "line",
      {
        y1: PAD.top,
        y2: PAD.top + plotH,
        stroke: "rgba(148,163,184,0.45)",
        "stroke-dasharray": "3 3",
      },
      cursor,
    );
    const markers = spec.series.map((_, i) =>
      el("circle", { r: 4.5, fill: PALETTE[i % PALETTE.length], stroke: "#12062a", "stroke-width": 1.5 }, cursor),
    );
    const hit = el("rect", { x: PAD.left, y: PAD.top, width: plotW, height: plotH, fill: "transparent" }, svg);

    const tip = document.createElement("div");
    tip.className = "bot-chart-tip";
    container.appendChild(tip);

    function hide() {
      cursor.setAttribute("visibility", "hidden");
      tip.style.display = "none";
    }

    function show(clientX) {
      const rect = svg.getBoundingClientRect();
      if (!rect.width) return;
      const sx = ((clientX - rect.left) / rect.width) * W;
      let idx = 0;
      let best = Infinity;
      for (let i = 0; i < spec.labels.length; i++) {
        const d = Math.abs(xAt(i) - sx);
        if (d < best) {
          best = d;
          idx = i;
        }
      }
      const x = xAt(idx);
      vline.setAttribute("x1", x);
      vline.setAttribute("x2", x);
      spec.series.forEach((s, i) => {
        markers[i].setAttribute("cx", x);
        markers[i].setAttribute("cy", yAt(s.values[idx]));
      });
      cursor.setAttribute("visibility", "visible");

      tip.textContent = "";
      const head = document.createElement("div");
      head.className = "bot-chart-tip-title";
      head.textContent = spec.labels[idx];
      tip.appendChild(head);
      spec.series.forEach((s, i) => {
        const row = document.createElement("div");
        const dot = document.createElement("i");
        dot.style.background = PALETTE[i % PALETTE.length];
        row.append(dot, document.createTextNode(`${s.label}: ${fmt(s.values[idx])}${spec.unit}`));
        tip.appendChild(row);
      });
      tip.style.display = "block";
      const svgRect = svg.getBoundingClientRect();
      const containerRect = container.getBoundingClientRect();
      const cw = containerRect.width;
      const plotLeft = svgRect.left - containerRect.left;
      const left = Math.min(
        Math.max(0, plotLeft + (x / W) * svgRect.width - tip.offsetWidth / 2),
        Math.max(0, cw - tip.offsetWidth),
      );
      tip.style.left = `${left}px`;
      tip.style.top = `${legend.offsetHeight + 2}px`;
    }

    hit.addEventListener("pointermove", (e) => {
      if (e.pointerType === "mouse") {
        e.preventDefault();
        show(e.clientX);
      }
    });
    hit.addEventListener("pointerdown", (e) => {
      e.preventDefault();
      show(e.clientX);
    });
    hit.addEventListener("pointerleave", (e) => {
      if (e.pointerType === "mouse") hide();
    });
    container.dataset.botChartReady = "1";
  }

  function render(root) {
    const scope = root && typeof root.querySelectorAll === "function" ? root : document;
    for (const container of scope.querySelectorAll(".bot-chart[data-chart]")) renderChart(container);
  }

  window.GhostBotSDK = { render };
  render(document);
  document.addEventListener("pointerdown", (e) => {
    if (e.target?.closest?.(".bot-chart")) return;
    for (const tip of document.querySelectorAll(".bot-chart-tip")) tip.style.display = "none";
  });
})();
