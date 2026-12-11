import { ArrowUpRight, Search } from "lucide-react";
import { useEffect, useRef, useState } from "react";

type Command = { id: string; label: string };

export function CommandPalette({
  open,
  commands,
  onClose,
  onNavigate,
}: {
  open: boolean;
  commands: readonly Command[];
  onClose: () => void;
  onNavigate: (id: string) => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const [filter, setFilter] = useState("");
  const results = commands.filter((command) =>
    command.label.toLowerCase().includes(filter.trim().toLowerCase()),
  );

  useEffect(() => {
    const element = dialog.current;
    if (open && !element?.open) {
      element?.showModal();
      search.current?.focus();
    }
  }, [open]);

  function run(command: Command) {
    dialog.current?.close();
    onNavigate(command.id);
  }

  return (
    <dialog
      ref={dialog}
      className="command-panel"
      aria-labelledby="command-title"
      onClose={onClose}
      onClick={(event) => {
        if (event.target === event.currentTarget) event.currentTarget.close();
      }}
      onKeyDown={(event) => {
        if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
        const options = Array.from(
          dialog.current?.querySelectorAll<HTMLButtonElement>(
            "button[data-command]",
          ) ?? [],
        );
        if (!options.length) return;
        event.preventDefault();
        const index = options.findIndex(
          (item) => item === document.activeElement,
        );
        const step = event.key === "ArrowDown" ? 1 : -1;
        options[
          index < 0
            ? step > 0
              ? 0
              : options.length - 1
            : (index + step + options.length) % options.length
        ]?.focus();
      }}
    >
      <div className="command-content">
        <div className="command-header">
          <h2 id="command-title">Go to workspace</h2>
          <kbd>Esc</kbd>
        </div>
        <label className="command-search">
          <Search size={17} />
          <input
            ref={search}
            aria-label="Search workspaces"
            placeholder="Search workspaces…"
            value={filter}
            onChange={(event) => setFilter(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && results[0]) run(results[0]);
            }}
          />
        </label>
        <div className="command-results">
          {results.map((command) => (
            <button data-command key={command.id} onClick={() => run(command)}>
              {command.label}
              <ArrowUpRight size={15} />
            </button>
          ))}
          {!results.length && <p role="status">No matching workspaces.</p>}
        </div>
      </div>
    </dialog>
  );
}
