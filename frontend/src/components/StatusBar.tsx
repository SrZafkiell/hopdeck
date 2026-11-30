import { useState } from "react";
import { nextTheme, saveTheme, savedTheme, type Theme } from "../theme";
import type { Snapshot } from "../types";

interface StatusBarProps {
  snapshot: Snapshot;
}

// One line at the bottom of the window: what is loaded, what cannot be read and how much
// of it is connected, then the color theme, which a press moves to the next one.
export function StatusBar({ snapshot }: StatusBarProps) {
  const [theme, setTheme] = useState<Theme>(savedTheme);
  const loaded = snapshot.decks.filter((deck) => deck.problems.length === 0);
  const broken = snapshot.decks.length - loaded.length;
  const tunnels = loaded.flatMap((deck) => deck.tunnels);
  const connected = tunnels.filter(
    (tunnel) => tunnel.state === "connected",
  ).length;

  let summary = "No deck files loaded";
  if (snapshot.error) {
    summary = "The decks folder cannot be read";
  } else if (loaded.length > 0) {
    summary = `${count(tunnels.length, "tunnel")} from ${count(loaded.length, "deck file")}`;
  }
  if (broken > 0 && !snapshot.error) {
    summary += `, ${count(broken, "deck file")} cannot be read`;
  }

  function changeTheme() {
    const next = nextTheme(theme);
    saveTheme(next);
    setTheme(next);
  }

  return (
    <footer className="status-bar">
      <span className="sb-tag">hopdeck</span>
      <div className="sb-live" role="status" aria-live="polite">
        <span className="sb-summary">{summary}</span>
        <span className="sb-connected">
          <span
            className={`led ${connected > 0 ? "tone-ok" : "tone-idle"}`}
            aria-hidden="true"
          />
          {connected} connected
        </span>
      </div>
      <button
        type="button"
        className="sb-theme"
        onClick={changeTheme}
        title="Change the color theme"
      >
        theme: {theme}
      </button>
    </footer>
  );
}

function count(amount: number, word: string): string {
  return `${amount} ${word}${amount === 1 ? "" : "s"}`;
}
