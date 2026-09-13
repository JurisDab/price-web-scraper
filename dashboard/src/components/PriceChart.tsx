import { useMemo, useRef, useState } from "react";
import type { PointerEvent } from "react";
import type { Snapshot } from "../types";

interface Props {
  snapshots: Snapshot[];
  currency: string;
}

const WIDTH = 640;
const HEIGHT = 220;
const PADDING = { top: 16, right: 16, bottom: 28, left: 56 };
const GRID_STEPS = 4;

export function PriceChart({ snapshots, currency }: Props) {
  const svgRef = useRef<SVGSVGElement>(null);
  const [hoverIndex, setHoverIndex] = useState<number | null>(null);

  const points = useMemo(
    () => [...snapshots].sort((a, b) => Date.parse(a.scraped_at) - Date.parse(b.scraped_at)),
    [snapshots],
  );

  if (points.length === 0) {
    return <p className="price-chart-empty">No price history yet — check back after the next scrape.</p>;
  }

  const prices = points.map((p) => p.price);
  const minPrice = Math.min(...prices);
  const maxPrice = Math.max(...prices);
  const pad = (maxPrice - minPrice) * 0.15 || maxPrice * 0.1 || 1;
  const yMin = Math.max(0, minPrice - pad);
  const yMax = maxPrice + pad;

  const plotWidth = WIDTH - PADDING.left - PADDING.right;
  const plotHeight = HEIGHT - PADDING.top - PADDING.bottom;

  const xFor = (i: number) =>
    points.length === 1 ? PADDING.left + plotWidth / 2 : PADDING.left + (i / (points.length - 1)) * plotWidth;
  const yFor = (price: number) => PADDING.top + plotHeight - ((price - yMin) / (yMax - yMin)) * plotHeight;

  const linePath = points.map((p, i) => `${i === 0 ? "M" : "L"} ${xFor(i).toFixed(1)} ${yFor(p.price).toFixed(1)}`).join(" ");

  const gridLines = Array.from({ length: GRID_STEPS + 1 }, (_, i) => {
    const value = yMin + ((yMax - yMin) * i) / GRID_STEPS;
    return { value, y: yFor(value) };
  });

  function handleMove(e: PointerEvent<SVGSVGElement>) {
    const svg = svgRef.current;
    if (!svg) return;
    const rect = svg.getBoundingClientRect();
    const x = ((e.clientX - rect.left) / rect.width) * WIDTH;

    let nearest = 0;
    let nearestDist = Infinity;
    points.forEach((_, i) => {
      const dist = Math.abs(xFor(i) - x);
      if (dist < nearestDist) {
        nearestDist = dist;
        nearest = i;
      }
    });
    setHoverIndex(nearest);
  }

  const hovered = hoverIndex !== null ? points[hoverIndex] : null;
  const lastIndex = points.length - 1;

  return (
    <div className="price-chart">
      <svg
        ref={svgRef}
        viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
        className="price-chart-svg"
        onPointerMove={handleMove}
        onPointerLeave={() => setHoverIndex(null)}
      >
        {gridLines.map(({ value, y }) => (
          <g key={value}>
            <line x1={PADDING.left} x2={WIDTH - PADDING.right} y1={y} y2={y} className="price-chart-grid" />
            <text x={PADDING.left - 8} y={y} className="price-chart-axis-label" textAnchor="end" dominantBaseline="middle">
              {value.toFixed(2)}
            </text>
          </g>
        ))}

        <path d={linePath} className="price-chart-line" fill="none" />

        <circle cx={xFor(lastIndex)} cy={yFor(points[lastIndex].price)} r={4} className="price-chart-end-dot" />

        {hovered && hoverIndex !== null && (
          <>
            <line
              x1={xFor(hoverIndex)}
              x2={xFor(hoverIndex)}
              y1={PADDING.top}
              y2={HEIGHT - PADDING.bottom}
              className="price-chart-crosshair"
            />
            <circle cx={xFor(hoverIndex)} cy={yFor(hovered.price)} r={4} className="price-chart-hover-dot" />
          </>
        )}
      </svg>

      {hovered && hoverIndex !== null && (
        <div
          className="price-chart-tooltip"
          style={{
            left: `${(xFor(hoverIndex) / WIDTH) * 100}%`,
            top: `${(yFor(hovered.price) / HEIGHT) * 100}%`,
          }}
        >
          <span className="price-chart-tooltip-value">
            {hovered.price.toFixed(2)} {currency}
          </span>
          <span className="price-chart-tooltip-date">{new Date(hovered.scraped_at).toLocaleString()}</span>
        </div>
      )}
    </div>
  );
}
