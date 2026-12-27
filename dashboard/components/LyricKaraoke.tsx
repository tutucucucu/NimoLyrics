"use client";

import { useEffect, useRef } from "react";

type Timed = { text: string; start: number; end: number };
type Word = Timed & { syllables?: Timed[] };
type Line = Timed & { words?: Word[] };
export type LyricDocument = {
  lines: Line[];
  precision: "plain" | "line" | "word" | "syllable";
  provider: string;
  sourceUrl?: string;
  credits?: { name: string; url: string }[];
};

// positionMs should read the local audio element's currentTime, or a locally
// extrapolated playback clock. No network requests are made by this component.
export function LyricKaraoke({
  document,
  positionMs,
}: {
  document: LyricDocument;
  positionMs: () => number;
}) {
  const root = useRef<HTMLDivElement>(null);
  const clock = useRef(positionMs);
  useEffect(() => { clock.current = positionMs; }, [positionMs]);
  useEffect(() => {
    let frame = 0;
    const rows = Array.from(root.current?.querySelectorAll<HTMLElement>("[data-line]") ?? []);
    const parts = rows.map(row => Array.from(row.querySelectorAll<HTMLElement>("[data-start]")));
    let active = -1;
    const tick = () => {
      const pos = clock.current();
      let lo = 0, hi = document.lines.length;
      while (lo < hi) {
        const mid = (lo + hi) >>> 1;
        if (document.lines[mid].start <= pos) lo = mid + 1;
        else hi = mid;
      }
      const next = document.precision === "plain" ? -1 : lo - 1;
      if (next !== active) {
        if (active >= 0) rows[active]?.removeAttribute("data-active");
        if (next >= 0) rows[next]?.setAttribute("data-active", "true");
        active = next;
      }
      if (active >= 0) {
        for (const part of parts[active] ?? []) {
          const start = Number(part.dataset.start), end = Number(part.dataset.end);
          const fraction = end > start ? Math.max(0, Math.min(1, (pos - start) / (end - start))) : Number(pos >= start);
          part.style.setProperty("--progress", `${fraction * 100}%`);
        }
      }
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => {
      cancelAnimationFrame(frame);
      rows.forEach(row => row.removeAttribute("data-active"));
    };
  }, [document]);
  const validLink = (value?: string) => {
    try { return value && new URL(value).protocol === "https:" ? value : undefined; }
    catch { return undefined; }
  };
  return (
    <div ref={root} className="nimo-karaoke">
      <style>{`
        .nimo-karaoke [data-line] { opacity: .55; transition: opacity .2s; }
        .nimo-karaoke [data-active] { opacity: 1; }
        .nimo-karaoke [data-active] [data-start] {
          color: transparent;
          background: linear-gradient(90deg, #a78bfa var(--progress, 0%), #aaa var(--progress, 0%));
          background-clip: text;
          -webkit-background-clip: text;
        }
      `}</style>
      {document.lines.map((line, i) => (
        <p key={i} data-line={i}>
          {line.words?.length ? line.words.map((word, j) => (
            <span key={j}>
              {(word.syllables?.length ? word.syllables : [word]).map((part, k) => (
                <span key={k} data-start={part.start} data-end={part.end}>{part.text}</span>
              ))}
            </span>
          )) : line.text}
        </p>
      ))}
      <small>
        {validLink(document.sourceUrl)
          ? <a href={validLink(document.sourceUrl)}>{document.provider === "Unison" ? "Lyrics from Unison" : document.provider}</a>
          : document.provider}
        {document.credits?.map((credit, i) => (
          <span key={i}> · <a href={validLink(credit.url)}>{credit.name}</a></span>
        ))}
      </small>
    </div>
  );
}
