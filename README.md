# Athar · أثر

**Find any past conversation with any AI agent on your PC — then read it or jump back in.**

You remember talking to *some* AI agent about *something*, weeks ago, in *some* project. Athar searches the local history of all your agents at once (Claude Code, Codex, Gemini CLI, Antigravity, Cursor, Copilot Chat, Cline, OpenCode and many more), in Arabic or English, and resumes the session in a new terminal tab.

- **One screen.** Type what you remember; results update as you type. An empty search shows your timeline, day by day.
- **Every agent on your machine,** discovered automatically. See [Supported agents](#supported-agents).
- **Never lose history.** Claude Code and Gemini CLI delete transcripts after 30 days by default. Athar keeps its own archive next to `athar.exe`, and it can recover conversations that AgentsView or Pi Session Manager already captured.
- **Arabic-aware search.** `مشروع` finds `المشروع` and `بمشروعي`, `احمد` finds `أحمد`, diacritics and hamza variants don't matter. English partial words work too (`deploy` finds `deployment`).
- **Private.** Everything stays on your PC. Athar only reads agent files (never writes to them). The only network request is a once-a-day update check, which you can turn off.

![Athar's timeline: sessions of three agents by day, with the selected conversation on the right](docs/images/timeline.png)

<details>
<summary><b>More screenshots</b></summary>

**Search**: `deploy` also finds "deployment" and "deployments", across agents.

![Search results for "deploy" from Claude Code and Gemini CLI](docs/images/search.png)

**Actions** (`Enter`): resume, read, copy the command or open the folder.

![The action menu of a session](docs/images/menu.png)

**Arabic**: `مشروع` finds `المشروع`.

![Arabic search results](docs/images/arabic.png)

**Read** (`O`): the whole conversation in your browser.

![The reading page](docs/images/reading.png)

The conversations shown are made up.

</details>

## Install

1. Download `athar_<version>_windows_amd64.exe` from [Releases](https://github.com/AbuDergham/Athar/releases/latest) and rename it to `athar.exe`.
2. Put it in a folder you own, for example `D:\Tools\Athar\`. Athar keeps its archive in `athar-data\` next to the exe, so the folder must be writable and not temporary.
3. Double-click it. The first run reads your agents' history (a minute or two); after that it opens instantly.

Windows SmartScreen may warn the first time because the exe is not code-signed. Choose *More info → Run anyway*. Release files are signed with [minisign](https://jedisct1.github.io/minisign/) and Athar verifies that signature before installing an update.

### Linux (early support)

From v1.5.0, download `athar_<version>_linux_amd64` (or `_arm64`) from [Releases](https://github.com/AbuDergham/Athar/releases/latest) and put it in a folder you own that is on your `PATH`:

```sh
mkdir -p ~/.local/bin
install -m 755 ~/Downloads/athar_*_linux_amd64 ~/.local/bin/athar
athar
```

The archive is kept in `~/.local/share/athar`. Keep Athar in a folder you can write to (not `/usr/local/bin`), so that it can [update itself](#updates).

- **Terminal:** sessions open in the terminal you run Athar in when it can tell, else `$TERMINAL`, else the system default. Supported: GNOME Terminal, Konsole, Xfce Terminal, kitty, WezTerm, Alacritty, foot, QTerminal, LXTerminal, Terminator, urxvt and xterm.
- **Copy (`C`)** needs `wl-clipboard` on Wayland, or `xclip` or `xsel` on X11.
- **Arabic** is shown right for your terminal automatically. If it ever looks reversed, set `arabic = "shaped"` or `"raw"` under `[display]` in `athar.toml`.

### Updates

Athar looks for a new version once a day and shows it at the bottom of the screen. It never installs one by itself: press `F2`, then `U` to see what's new, then `I` to install it. When there is no update, `F2` says so, and `U` checks again at once.

A copy built from source reports the version `dev` and cannot update itself; install a release instead.

## Use

| Key | Action |
|---|---|
| type | search (newest results first; words may be in different messages; `"exact phrase"`; words under 3 letters match titles and projects) |
| `↑` `↓` `PgUp` `PgDn` `Home` `End` | move |
| `Ctrl+↑` / `Ctrl+↓` | previous / next day in the timeline |
| `Enter` | actions for the selected session |
| `Shift+Enter` | resume the selected session **without permission prompts** right away, without opening the menu (e.g. `--dangerously-skip-permissions`) |
| `Tab` | filter by agent |
| `Ctrl+P` | filter by project: type part of its name, then `Enter` |
| `Ctrl+T` | filter by time (today, 7 days, 30 days, 12 months) |
| `#tag` | in the search box: only the sessions with that tag |
| `F2` | sources, archive, updates and help; `T` there shows your usage, `S` turns the daily sync on or off |
| `Esc` | clear the search, or quit |

Actions (`Enter`), which also work with the Arabic keyboard layout:

| Key | Action |
|---|---|
| `R` (ق) | resume the session in a new Windows Terminal tab (or open the project in the agent's app) |
| `F` (ب) | fork: resume as a new session (offered when the session is open in another window) |
| `!` | resume without permission prompts, at once (`Shift+Enter` on the list does the same without opening the menu) |
| `O` (خ) | read the whole conversation in your browser (Arabic displayed right-to-left) |
| `C` (ؤ) | copy the resume command |
| `D` (ي) | open the project folder |
| `B` | **bring a deleted Claude Code session back**: Athar rebuilds it from its archive as a new Claude session and resumes it, so Claude remembers the whole conversation (shown for Claude sessions the agent no longer has) |
| `N` (ى) | **continue in a new session**: starts Claude Code, Codex or Gemini CLI in the project folder with the old conversation to read (shown when a session can't be resumed) |
| `A` (ش) | **continue with another agent**: the same, with another of these agents that is installed |
| `E` (ث) | save the conversation as a Markdown file in your Downloads folder |
| `P` (ح) | pin the session to the top of the list, or unpin it |
| `T` (ف) | add or remove tags |

`B` is the only time Athar writes into an agent's folder, and only when you press it: it adds one new file, never changes an existing one, and checks the file reads back correctly before opening it. Tool outputs come back cut to their first 2 KB; the model's hidden reasoning is not kept.

`E` replaces passwords and keys it recognizes with `[hidden]`. It cannot recognize every secret, so read the file before you share it.

### Let your agents search your history

Athar can answer an agent's questions about your earlier conversations ("how did we fix the deploy last month?"). It is off until you add it to an agent. Use the full path of your Athar:

```sh
claude mcp add --scope user athar -- "D:\Tools\Athar\athar.exe" --mcp
codex mcp add athar -- "D:\Tools\Athar\athar.exe" --mcp
```

- **Only the current project.** The agent sees the sessions of the project folder it was started in. Add `--all-projects` after `--mcp` to let it search everything.
- **What it finds goes to the agent's provider,** like anything else the agent reads. Passwords and keys that Athar recognizes are hidden first.
- It only reads the archive, and opens no network port. It sees what the last sync saved.

### Keep the archive fresh

Athar syncs while it is open, quietly (low disk priority; it pauses after an hour without use). To also archive sessions when you don't open it for a while (agents delete old sessions after 30 days), press `F2`, then `S`: Athar then also syncs every day at 12:00, or as soon as the computer is on after that. `S` again turns it off.

It is a task named "Athar sync" in the Windows Task Scheduler (a window opens for a moment while it runs), or a systemd timer of your user on Linux (`athar-sync.timer`, which runs while you are logged in).

### Options

- `athar --sync` — sync once without the UI (for the scheduled task)
- `athar --mcp` — let an agent search this project's history; with `--all-projects`, all of it
- `athar --rescan` — re-read every source
- `athar --data-dir <path>` — keep the archive somewhere else
- `athar --no-update-check` — never contact GitHub
- `athar.toml` next to the exe — override resume commands, Arabic display (`auto`/`shaped`/`raw`), update checks

## Supported agents

| Agent | What Athar reads | Get back in |
|---|---|---|
| Claude Code (every config folder, incl. `CLAUDE_CONFIG_DIR`) | full conversations + prompt history of deleted sessions | `claude --resume` |
| Codex CLI / Codex in VS Code | full | `codex resume` |
| Gemini CLI | full | `gemini --resume` |
| Antigravity IDE | titles, dates, projects, plans and walkthroughs (conversations are encrypted) | opens Antigravity |
| Antigravity CLI (agy) | prompts | `agy --conversation` |
| OpenCode, Kilo Code, Hermes, ZCode, Zed | full | per agent |
| Cline, Kilo Code (legacy), Continue, GitHub Copilot Chat (VS Code) | full | opens VS Code / the editor |
| Cursor | full | opens Cursor |
| Qwen Code, Qoder, Neovate, Command Code, DeepSeek dsh, Codebuff | full or prompts | per agent |
| LM Studio, Trae, Windsurf | full / partial / dates only | opens the app |
| AgentsView and Pi Session Manager archives | imported (recovers sessions the agents deleted) | read only |

Missing your agent? See [CONTRIBUTING.md](CONTRIBUTING.md): an adapter is one Go package.

## Privacy and security

- No telemetry, no accounts, no listening ports.
- Agent files are opened with full sharing and closed immediately; SQLite databases are read from a private temporary copy, so agents are never blocked or modified.
- Commands built from conversation data are validated before they reach a shell.
- The archive is a plain SQLite file in `athar-data\` — as private as your agents' own files.

## Build from source

```sh
go build -o athar.exe ./cmd/athar   # Windows
go build -o athar ./cmd/athar       # Linux
go test ./...
```

The icon comes from `cmd/athar/winres/athar.ico` (drawn from the SVGs next to it); after changing it, run `go generate ./cmd/athar`.

Requires Go 1.26+. Design notes: [docs/superpowers/specs](docs/superpowers/specs).

## License

MIT © AbuDergham

---

## بالعربي

![البحث بالعربي في أثر](docs/images/arabic.png)

**أثر** أداة بتلاقيلك أي محادثة قديمة مع أي وكيل ذكاء اصطناعي على جهازك، وبتخليك تقرأها أو تكمّلها.

بتتذكر إنك حكيت مع وكيل ما عن شي ما، بمشروع ما، من كم أسبوع؟ اكتب اللي بتتذكره، وأثر بيدوّر بسجل كل الوكلاء مرة وحدة: Claude Code و Codex و Gemini و Antigravity و Cursor و Copilot و Cline و OpenCode وغيرهم.

- **شاشة وحدة:** اكتب، والنتايج بتطلع وإنت عم تكتب، الأحدث فوق والأقدم تحت. وإذا البحث فاضي بيطلعلك تسلسل شغلك يوم بيوم.
- **ما بيضيع شي:** Claude Code و Gemini بيمحوا الجلسات بعد 30 يوم. أثر بيحتفظ بنسخة دائمة جنب البرنامج، وبيقدر يرجّع الجلسات اللي كانت محفوظة عند AgentsView أو Pi Session Manager.
- **بحث عربي ذكي:** "مشروع" بتلاقي "المشروع" و"بمشروعي"، و"احمد" بتلاقي "أحمد"، والتشكيل والهمزات ما بيأثروا.
- **خاص:** كل شي بيضل على جهازك. أثر بيقرأ ملفات الوكلاء بس وما بيعدّل عليها، والاتصال الوحيد بالنت هو فحص التحديثات مرة باليوم، وفيك تطفيه.

**التشغيل:** نزّل `athar.exe` من [Releases](https://github.com/AbuDergham/Athar/releases/latest)، حطّه بمجلد إلك (مثلاً `D:\Tools\Athar`)، ودبل كليك. أول مرة بياخد دقيقة أو ثنتين ليقرأ السجل، وبعدها بيفتح فوراً.

**الأزرار:** اكتب لتبحث · `Shift+Enter` بيكمّل الجلسة فوراً بدون أسئلة إذن (dangerously) · `Enter` للخيارات: `R`/ق كمّل الجلسة بتاب جديد · `O`/خ اقرأها بالمتصفح (العربي مرتب) · `C`/ؤ انسخ الأمر · `D`/ي افتح المجلد · `Tab` اختار الوكيل · `Ctrl+T` الفترة · `F2` المصادر والمساعدة. · `B` بيرجّع جلسة Claude محذوفة وبيكمّلها، و `N` بيفتح جلسة جديدة بتقرأ المحادثة القديمة.

**كمان:** `A`/ش كمّل المحادثة مع وكيل تاني · `E`/ث احفظها ملف Markdown (كلمات السر والمفاتيح المعروفة بتنخفى، بس اقرأ الملف قبل ما تشاركه) · `P`/ح ثبّتها فوق · `T`/ف حطلها وسوم، ودوّر عليها بـ `#وسم` · `Ctrl+P` اختار المشروع · `F2` وبعدها `S`/س للمزامنة اليومية و `T`/ف لإحصائيات استخدامك.
