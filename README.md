# snow

Snow is a terminal for directing AI coding agents. Today it is a fast,
native replacement for tmux on Windows and Linux: shells in panes and
windows, sessions that keep running when you close the terminal, and
sessions that survive a reboot. It runs natively on Windows, and in WSL and
Linux, as one program.

For the intended agent cockpit, architecture boundaries, and open design choices,
see [DESIGN.md](DESIGN.md). Contributor instructions are in [AGENTS.md](AGENTS.md).
The design distinguishes current capabilities from planned work.

## Install

### Windows

In PowerShell:

```powershell
irm https://raw.githubusercontent.com/emmyfong/snow/main/install.ps1 | iex
```

The script downloads the latest release for your machine, checks it against
the release's checksums, installs `snow.exe` to
`%LOCALAPPDATA%\Programs\snow`, and adds that folder to your user PATH.
Open a new terminal afterwards. For a given version, set
`$env:SNOW_VERSION = "v0.1.0"` before running it.

Or download `snow_windows_amd64.zip` from the
[latest release](https://github.com/emmyfong/snow/releases/latest), unzip
it, and put `snow.exe` in a folder on your `PATH`. Snow runs in Windows
Terminal, and in WSL profiles from Windows.

### Linux and WSL

```sh
curl -fsSL https://raw.githubusercontent.com/emmyfong/snow/main/install.sh | sh
```

The script downloads the latest release for your machine, checks it against
the release's checksums, and installs `snow` to `~/.local/bin`. For a given
version or another folder, set the variables for `sh`, after the pipe:
`curl -fsSL .../install.sh | SNOW_VERSION=v0.1.0 SNOW_INSTALL_DIR=~/bin sh`. On Debian and Ubuntu you can also install the `.deb` from the
release: `sudo apt install ./snow_amd64.deb`.

### macOS

```sh
curl -fsSL https://raw.githubusercontent.com/emmyfong/snow/main/install.sh | sh
```

The script downloads the latest release for your Mac, checks it against
the release's checksums, and installs `snow` to `~/.local/bin`. The same
`SNOW_VERSION` and `SNOW_INSTALL_DIR` variables work as on Linux. macOS
does not put `~/.local/bin` on your PATH by default, and the script tells
you when it is missing. To add it, put this line in `~/.zshrc` and open a
new terminal: `export PATH="$HOME/.local/bin:$PATH"`.

Or download `snow_darwin_arm64.tar.gz` (Apple silicon) or
`snow_darwin_amd64.tar.gz` (Intel) from the
[latest release](https://github.com/emmyfong/snow/releases/latest),
extract it (`tar -xzf snow_darwin_arm64.tar.gz`), and put `snow` in a
folder on your `PATH`. The binary is not signed, so macOS blocks a copy
that a browser downloaded. Clear the block for that one file:
`xattr -d com.apple.quarantine ./snow`. The install script does not need
this step.

Each release also has a Homebrew cask, `snow.rb`. Homebrew installs a
cask only from a tap, so put the cask in a local tap. Run these commands
in the folder where you downloaded `snow.rb`:

```sh
brew tap-new --no-git "$USER/local"
tap="$(brew --repository "$USER/local")"
mkdir -p "$tap/Casks" && cp snow.rb "$tap/Casks/"
brew install --cask "$USER/local/snow"
```

The cask clears the Gatekeeper block itself. To update, download the
newer `snow.rb`, copy it to `"$(brew --repository "$USER/local")/Casks/"`,
and run `brew upgrade --cask snow`.

### From source

With Go installed: `go install github.com/emmyfong/snow/cmd/snow@latest`.

To run a build of your own checkout as plain `snow`, let the install
script build it. It puts the build where a release goes and adds that
folder to PATH. Run it again after you pull to update. In PowerShell, in
the checkout:

```powershell
try { $env:SNOW_SOURCE = "."; .\install.ps1 } finally { Remove-Item Env:SNOW_SOURCE -ErrorAction SilentlyContinue }
```

In Linux, macOS, or WSL: `SNOW_SOURCE=. sh install.sh`. The build runs code from
the checkout, and `go` may download its toolchain and modules, so build
only a checkout you trust.

A Snow server that still runs keeps its old build. When `snow` meets a
server of another version, it says so and asks to restart it. Say `y`
to start the new build; programs in the server's panes stop, and saved
sessions come back. Say `n` to keep working in the old server.

## First run

Run `snow`. It starts a background server and opens the home page, which
lists your sessions. Press Enter with the name box empty to open the
new-session dialog. Keep `Shell` and `No layout`, then press Enter
to start a session with one shell pane. This path does not need a provider
API key. To open native Chat in the session,
press `Ctrl+b :`, type `chat`, and press Enter.

To start native Chat directly, type a new session name on the home page
and press Enter. An existing name attaches to that session. `snow <name>`
uses the same rule.

In Chat, use `/login` to save a provider key and `/model` to choose a model.
With no saved key, Chat shows how to connect one. If no model is configured,
choose one before sending the first message. To cancel the new-session
dialog, press `Esc`; Snow returns to Home without creating a session.

```text
snow           open the home page
snow <name>    attach to session <name>, or create it
snow auth      save or remove provider API keys
snow claude    configure Snow's hooks and MCP server in Claude Code
snow version   print the version
snow help      show the commands
```

Inside a session, `Ctrl+b` then `d` goes back to the home page; the session
keeps running. Press `Ctrl+b` and wait half a second to see every key.

### Claude Code panes

Snow runs Claude Code, Anthropic's coding agent, in a pane. Install it from
[claude.com/claude-code](https://claude.com/claude-code) and log in with
`claude` once. Snow uses your own `claude` and your own login: it never
reads, stores, or forwards your Claude Code login or tokens.

`Ctrl+b a` opens a Claude Code pane beside the focused pane, in its folder.
Next to a WSL pane it runs the `claude` inside that distribution. The
profile picker (`Ctrl+b %`, `"`, `c`) lists "Claude Code" when Snow finds
`claude` on your PATH, and "Claude Code (Ubuntu)" for a WSL distribution
that has it and ran when the Snow server started. A distribution started
later joins the picker after the first `Ctrl+b a` in one of its panes,
which always looks again. When Snow finds no `claude`, `Ctrl+b a` says how
to install it. A saved session starts `claude` again in its folder.
Snow finds the Windows side of a WSL pane at `/mnt/<drive>`, WSL's default
mount point.

Run `snow claude setup` once so Snow can show which agent needs you. It
adds one hook, `snow hook`, to `~/.claude/settings.json` (or the file in
`CLAUDE_CONFIG_DIR`) and registers Snow's MCP server through Claude Code's
`claude mcp` command. It shows each change and asks first. It keeps every
other setting and hook, and saves a copy as `settings.json.snow.bak`. On
Windows it offers each WSL distribution that has `claude` too.
`snow claude status` reports whether both the hooks and MCP server are set.
`snow claude remove` removes only Snow's hook and MCP registration. Restart
Claude Code sessions to use the changes. The hook reports agent activity to
Snow. MCP lets the Claude Code agent list and read terminal panes in the same
Snow session and request typing in another pane. Snow refuses requests to its
own pane, another agent's pane, and ended panes. Claude Code controls whether
to ask for approval before typing. Until the hooks are set, the home page says
so while a Claude Code pane is open. Run `snow claude setup` with
snow under its own name, `snow` or `snow.exe`. A settings file holds one
Snow hook: in a WSL distribution, the Windows `snow.exe` sets it for the
panes of the Windows Snow, and a Linux `snow` there replaces it with its
own when you run setup inside the distribution.

With the hooks set, each window's tab in the status bar shows the state
of its agents after the name: `○` idle, `◐` working, `●` needs you (a
permission question or another answer). A window that needs you is
drawn in the prompt colors. The home page marks a session with "needs
you", and the count when more than one agent waits. Claude Code's hooks do
not say when you answer its question, so a key or a paste you send to a
pane that needs you shows it as working until its next hook. Snow's own chat panes
show the same marks. A terminal with no colors shows `-`, `~`, and `!`.

`Ctrl+b w` opens the agents board: every agent in the session, with its
folder, state, and wait time. `Ctrl+b i` opens the needs-you inbox: every
agent in every session that waits for you, oldest first. Enter jumps to the
selected agent's pane, and you answer there.

### Parallel agents in worktrees

`Ctrl+b A` opens the new agent form. `agents new` in the `Ctrl+b :`
list, `/agents new` in a chat, and "New agent in worktree..." in the
pane menu open it too. Type the folder and, if you want, a branch name,
then pick a Claude Code profile and press Enter. In a git repository,
Snow makes a new branch and a worktree for it in
`<repo>/.worktrees/<branch>`, and starts Claude Code there in a new
window named after the branch. From a folder below the top of the
repository, the agent starts in the same folder of its worktree. An empty branch field gives `agent/1`,
`agent/2`, and so on: the first number with no branch. A folder outside
git is used as it is, and only one agent may work in it at a time. The
agents board shows each agent's repository and branch.

Closing an agent pane that has a worktree asks what to do with the
worktree: keep it or remove it. The branch always stays. Snow never
removes a worktree with uncommitted changes or commits that no branch
holds; it keeps the worktree and says why.

#### Roles

A role starts an agent with extra instructions, a Claude Code permission
mode, or both. Add a `[role.<name>]` table to `~/.snow/config.toml`; the
new agent form lists each role.

```toml
[role.reviewer]
title = "Reviewer"
instructions = "Review the diff on this branch. Report findings; do not fix them."
permission_mode = "plan"

[role.tester]
instructions = "Write tests for the changed code. Do not change other code."
```

Instructions go after Claude Code's own system prompt, so your
`CLAUDE.md` files still apply. Instructions only ask: Claude Code can
still edit files and run commands. `permission_mode` is enforced by
Claude Code: `plan` keeps the agent from editing files and running
commands, and only a role with `plan` shows as read-only. A role with
instructions alone shows "not enforced". The other modes are
`acceptEdits`, `auto`, `dontAsk`, and `manual`. Snow does not allow
`bypassPermissions` in a role. Snow writes the instructions to
`~/.snow/roles/` when an agent starts. A saved session starts the agent
again in its role; a role no longer in `config.toml` restores the agent
without one.

### Git pane

The git pane shows the changes in the folder of the pane you open it
from: `/open git` in a chat, `Ctrl+b O`, or "Open pane..." in the pane
menu. Opened beside an agent, it shows that agent's worktree. The `ide`
layout puts one on the right.

The header shows the branch and how far it is ahead of or behind its
upstream. Staged changes come first, then the others. In the list, `s`
stages the selected file, `u` unstages it, `Space` does whichever fits,
`a` stages every change in the repository, and `Enter` or `d` shows its diff. `c` opens a
box for the commit message: `Enter` commits, `Ctrl+J` adds a line, and
`Esc` closes the box and keeps the message. `r` reads the folder again;
the pane also reads it every few seconds, without taking git's index
lock, so it never makes an agent's own `git add` or `git commit` fail. Click a file to select it,
click it again for its diff, and click a key hint to press its key.

A repository with more than one worktree lists them under the changes:
each worktree's folder, its branch or `detached`, `locked` when git has
locked it, and the window of the agent that works in it. `*` marks the
worktree the pane shows. `Enter` on a worktree goes to its agent's pane;
on a worktree with no agent, it opens a terminal there in a new window.

The history lists the newest 50 commits. A commit shows the agent that
made it only when Snow saw it happen: the agent's Claude Code hooks
reported a `git commit`, and HEAD moved onto that commit by exactly one
commit during that call. This works for Claude Code on Windows, in WSL,
and on Linux and macOS. Every other commit shows `unknown`. Snow never guesses from a
commit's text or author, and it never adds trailers or changes authors.
Snow keeps these marks in memory, so they reset when the server restarts.

Git runs as you would run it, with your own identity and hooks, in the
WSL distribution for a WSL folder. Snow never changes git config and adds
nothing to a commit message. A commit git refuses, for example because a
hook failed, keeps your message and shows git's error. The pane has no
action that discards changes.

### Viewer tabs

Click a file in the Files pane to preview it. The next preview replaces the
italic tab. Double-click the file or its tab, or press Enter on the file in
the Files pane, to keep the tab open.

Click a tab or use `[` and `]` in the viewer to switch tabs. Click the shown
tab's close mark or press Ctrl+w to close it. In Git, choose **Open in viewer**
or press `o` on a changed file to preview it. Saved sessions remember the tabs
and which one was open.

### Desktop notifications

Snow shows a desktop notification when an agent starts to need you or
finishes a turn. It skips the notification when the agent's pane is the
focused pane of a Snow window whose terminal has focus, because you already
see the result. Turn the events off in `[notify]`:

```toml
[notify]
needs_you = true      # false: no notification when an agent waits
turn_end = true       # false: no notification when a turn ends
```

### Agent profiles

An agent profile runs a program in a pane with its own environment, for
example Claude Code through a gateway such as OmniRoute. Add an
`[agent.<name>]` table to `~/.snow/config.toml` and restart the Snow
server (see "Other providers"). The profile picker lists each profile
after "Claude Code", by its `title`, or by its name when it has none.

```toml
[provider.omniroute]
base_url = "http://localhost:20128/v1"

[agent.claude-free]
title = "Claude Code (free)"
command = ["claude"]

[agent.claude-free.env]
ANTHROPIC_BASE_URL = "http://localhost:20128"
ANTHROPIC_AUTH_TOKEN = "$secret:omniroute"
```

A value `"$secret:<name>"` is read from the credential store when the
pane starts, so a token never goes in `config.toml`. Save it with
`snow auth login <name>`. When `<name>` is a `[provider.<name>]` table,
the profile uses that provider's key; another name is saved as a token
that Snow cannot check. `<NAME>_API_KEY` in the environment takes
precedence, as for providers. Snow refuses a literal value for a variable
whose name ends in `_KEY`, `_TOKEN`, `_SECRET`, or `_PASSWORD` (`""` is
allowed), and a profile that sets `ANTHROPIC_BASE_URL` with no
`ANTHROPIC_AUTH_TOKEN` or `ANTHROPIC_API_KEY`: Claude Code would send
your own login to the other host.

A profile's pane does not inherit `ANTHROPIC_API_KEY`,
`ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL`, or a provider key variable
such as `OPENAI_API_KEY` from the Snow server; only the profile's own
`env` sets them. A profile whose program is `claude` shows agent states
like the built-in "Claude Code" profile. Other programs run as they are.
Profiles run on the server's machine, not inside a WSL distribution. The
built-in "Claude Code" profile always uses your own `claude` login.

Never connect a Claude Free, Pro, or Max login inside the gateway.
Anthropic allows those logins only in Claude Code and Claude.ai, and a
gateway that forwards one breaks that rule and puts your account at risk.
Connect the gateway to API keys or to other providers' free tiers.

### Provider keys

Snow connects to Anthropic (Claude) and OpenAI with your API key.

```text
snow auth login anthropic   check a key and save it
snow auth logout openai     remove a saved key
snow auth status            show which providers have a key
```

Keys go to the OS credential store, or to `~/.snow/credentials` (readable
only by you) where the system has none. `ANTHROPIC_API_KEY` or
`OPENAI_API_KEY`, when set, takes precedence over a saved key.

### Other providers

Snow also connects to any service that speaks the OpenAI Responses or
Chat Completions API, such as OmniRoute, OpenRouter, Ollama, or a local
server. Add a
`[provider.<name>]` table to `~/.snow/config.toml`, then restart the
Snow server so it reads the file: stop it and run `snow`. Your sessions
come back as saved sessions. On Linux and macOS:

```sh
pkill -f 'snow server'
```

On Windows, in PowerShell:

```powershell
Get-CimInstance Win32_Process -Filter "Name='snow.exe'" | Where-Object CommandLine -match ' server$' | ForEach-Object { Stop-Process -Id $_.ProcessId }
```

```toml
[provider.omniroute]
base_url = "http://localhost:20128/v1"
no_key = true                  # the service takes no key
start = ["npx", "omniroute"]   # run this when the address answers nothing

[provider.openrouter]
base_url = "https://openrouter.ai/api/v1"
# models = ["qwen/qwen3-coder:free"]   # only for a service with no model list

[provider.ollama]
base_url = "http://localhost:11434/v1"
no_key = true
api = "chat"                   # the service serves Chat Completions only
```

Its models show in `/model` as `<name>/<model>`, for example
`openrouter/qwen/qwen3-coder:free`. Save its key with
`snow auth login openrouter` or `/login`, or set `OPENROUTER_API_KEY`.
A key never goes in `config.toml`. A model with no known price shows tokens
instead of a cost. A service with no model list cannot check a key, so
Snow saves it unchecked and says so. Over `http://` the key goes in clear
text, so use `http://` only for a service on your own machine or network.

A service speaks the Responses API unless its table says otherwise.
Ollama, LM Studio, llama.cpp, vLLM, and some gateways serve only the Chat
Completions API. For such a service, set `api = "chat"`, and Snow sends
each turn to `<base_url>/chat/completions`. Snow does not try the other
API when one fails: the table says which one the service speaks. On the
`chat` API Snow sends no reasoning effort and shows no reasoning.
#### Starting a gateway

With `start`, Snow runs the program when the server starts and the address
does not answer. It writes the program's output to
`~/.snow/logs/<name>.log`, waits up to two minutes for the address, and
stops the program's process tree when the server exits. Snow never stops a
gateway it did not start: a service you started by hand is used as it is
and left running. `/model` shows `starting` or `failed, see <log>` for the
gateway. `snow auth status` asks the address and shows `ready` or `not
answering yet`.

`start` runs a command from `config.toml`, so keep the file your own:
anyone who can write it can run a program as you. Snow allows `start` only
when `base_url` names this machine: `localhost`, `127.0.0.1`, or `::1`. A
remote service is not Snow's to start.

Use only accounts that the service's vendor allows in other apps.
Anthropic states that apps other than Claude Code and Claude.ai may not
use a Claude Free, Pro, or Max login, and a gateway such as OmniRoute does
not change that: use an API key, or run Claude Code itself in a Snow pane.

### Home page commands

Type `/` on the home page to see them. Tab completes, Enter runs.

| Command | Does |
|---|---|
| `/new [name]` | Start or open a session |
| `/sessions` | Show the sessions |
| `/rename [session] <name>` | Rename the selected session, or the one named |
| `/kill [session]` | End a session and its programs (asks first) |
| `/theme [name]` | Pick the colors; the list previews each theme |
| `/help` | Show commands and keys |
| `/quit` | Leave Snow; sessions keep running |

## Keys

Every key in a session starts with the prefix, `Ctrl+b`, as in tmux.

| Key after `Ctrl+b` | Does |
|---|---|
| `%` | Split right |
| `"` | Split down |
| `c` | New window |
| `a` | Claude Code pane beside the pane, in its folder |
| `A` | New agent in its own worktree and window |
| `O` | Open a pane of a kind from a list, or focus the one the window has |
| `n`, `p` | Next and previous window |
| `0` to `9` | Go to window 0 to 9 |
| `,` | Rename the window |
| `x` | Close the pane (asks first; for an agent, also asks about its worktree) |
| `&` | Close the window (asks first) |
| `z` | Zoom the pane, or unzoom |
| `E` | Even out the panes |
| `Space` | Arrange the window from a layout preset: `ide`, `focus`, `review` |
| Arrows | Focus the pane in that direction |
| `Ctrl` + arrows | Resize the pane by 1 cell |
| `Alt` + arrows | Resize the pane by 5 cells |
| `[` | Copy mode |
| `s` | Switch to another session from a list |
| `w` | Agents board: every agent in this session (`agents new` in `:` starts one) |
| `i` | Needs-you inbox: every agent that waits for you |
| `:` | Command list: `new`, `switch`, `rename`, `kill`, `chat` (Snow's own chat), `agents [new]`, `theme`, `open`, `layout` for this session |
| `d` | Detach: home page; Esc quits Snow |
| `Ctrl+b` | Send `Ctrl+b` to the program |

Typing `exit` in a shell closes its pane, as in tmux. In the last pane it
ends the session and shows the home page; Esc there quits Snow.

### Copy mode

`Ctrl+b [` reads a pane's history. The mouse wheel over a pane, or dragging
across it, opens copy mode too.

| Key | Does |
|---|---|
| Arrows, `h` `j` `k` `l` | Move |
| `PgUp` `PgDn`, `Ctrl+b` `Ctrl+f` | Page up and down |
| `Ctrl+u` `Ctrl+d` | Half a page up and down |
| `0` `$`, `Home` `End` | Start and end of the line |
| `g` `G` | Top and bottom of the history |
| `?` `/` | Search older and newer lines; `n` `N` repeat |
| `v` | Start a selection |
| `y`, `Enter` | Copy the selection and leave |
| `q`, `Esc` | Leave |

### Chat

A chat pane talks to Snow's agent in the pane's folder. Open one with `chat`
in `Ctrl+b :`, or bind the `new-chat` action to a key. It sits in the same
windows and layouts as terminal panes. The top bar shows the model, which
is always visible, and the approval mode. It also shows how full the
context is and the estimated cost.

| Key | Does |
|---|---|
| `Enter` | Send the message; during a turn it waits in the queue |
| `Shift+Enter`, `Alt+Enter`, `Ctrl+J` | New line |
| `Esc` | Stop the running turn |
| `PgUp` `PgDn`, arrows, wheel | Scroll; `End` or typing returns to the latest text |
| `Tab`, `Shift+Tab` | Select a tool call; `Enter` or a click shows its details |
| `y` `a` `n` `d` | When a tool asks and the message line is empty: yes, always for this tool, no (with a reason), show the diff or the rest of a long input |
| Arrows, `Tab`, `j` `k`, `1`-`9`, `Space`, `Enter` | When the agent asks a question: move, pick, check (when it takes more than one answer), and answer. "Other" takes a typed answer. After `Esc` the question stays, and only the arrows, `Tab`, `Space`, and `Enter` reach it while the message line is empty; an answer starts a new turn, and a new message moves on |
| `Ctrl+T` | Show or hide the agent's task list above the message line |

#### Chat commands

Type `/` in the message line to see them. Tab completes, Enter runs.

| Command | Does |
|---|---|
| `/model [id]` | Pick a model and its effort, or switch to `provider/model` |
| `/login` | Save a provider key |
| `/logout` | Remove a saved provider key |
| `/new` | Start a new conversation in this pane, in the same folder |
| `/resume` | Open a past conversation; `Ctrl+a` lists every folder |
| `/compact` | Ask an idle Claude Code chat to compact its context when supported |
| `/rename [title]` | Rename the conversation |
| `/mode [ask\|auto]` | Set when tools wait for you; with no word, pick from a list |
| `/effort [level]` | Set the effort from the next turn; `default` lets the provider choose |
| `/open [kind]` | Open a pane of that kind beside the chat, or focus the one the window has; with no kind, pick from a list |
| `/layout [name]` | Arrange the window as `ide`, `focus`, or `review`; with no name, pick from a list |
| `/agents [new]` | Show the agents board; `new` starts an agent in a worktree |
| `/help` | Show the commands and keys |

In a Claude Code chat, Snow shows automatic compaction when Claude reports
it. The transcript shows the token count before compaction when available.
Claude Code's compaction event does not report a count after compaction.
Claude Code manages its own history and compaction threshold. Previously
saved messages and task decisions stay in Snow's conversation.

A layout keeps the panes it reuses running. Panes it does not hold move to
a background window named after its first pane; nothing closes. Kinds Snow
cannot open are left out, and the status bar says so.
After a layout change, Snow remembers the chat window's layout for the
project (the git repository above the folder, or the folder) in
`~/.snow/projects`. A session created from a typed name there starts with
that layout. In the new-session dialog, `No layout` starts only the selected
pane, and a selected preset applies instead of the remembered layout.
Remembering layouts follows `[sessions] save`.

`/new` and `/resume` wait for a running turn to end: press `Esc` first. A
conversation that another pane shows is not opened twice; `/resume` moves
focus to that pane. A model refuses an effort level it does not take, and
the message lists the levels it does.

The approval box lists the whole input of the call. A message holds at most
16 KiB, and at most four messages wait while a turn runs.

### Mouse

Click a pane to focus it, or a window tab to show it. Drag a border to
resize. Right-click for a menu of common actions, each with its key. A program that
uses the mouse, such as `htop` or `vim`, gets the clicks; hold `Ctrl` to
open the menu over it.

## Configuration

Snow reads `~/.snow/config.toml` (`%USERPROFILE%\.snow\config.toml` on
Windows). Every setting is optional. This file shows each one with its
default; the lines starting with `#` are examples to copy:

```toml
[keys]
prefix = "C-b"        # the prefix key, in tmux notation: C- Ctrl, M- Alt, S- Shift

[keys.bind]           # your changes to the keys after the prefix; none by default
# "|" = "split-right" # key = action
# "%" = "none"        # "none" removes a key

[scrollback]
lines = 2000          # lines each pane keeps above its screen

[profile]
default = ""          # the shell new panes start with; empty means the first found
# default = "Ubuntu"

[theme]
name = "default"      # or Frost, Campbell, One Half Dark, Dark+, Solarized Dark,
                      # Dracula, Nord, Gruvbox Dark, Tokyo Night,
                      # Catppuccin Mocha, OpenCode, Clay
background = "theme"  # "terminal" keeps the terminal background and text colors
                      # theme colors require a terminal that reports its defaults

[sessions]
save = true           # false saves nothing
lines = 2000          # output lines saved per pane, 0 to 2000

[chat]
model = ""            # "provider/model"; empty: choose before first message
effort = ""           # for example "high"; empty: the provider's choice
usage = true          # false hides the context gauge and the cost
claude_skill_projects = [] # absolute paths to trusted native project folders

[notify]
needs_you = true      # false: no notification when an agent waits
turn_end = true       # false: no notification when a turn ends

# [provider.omniroute]                  # a service that speaks the OpenAI API;
# base_url = "http://localhost:20128/v1"  # see "Other providers"
# no_key = true
# models = []
# start = ["npx", "omniroute"]          # run when the address answers nothing
# api = "responses"                     # or "chat", for a Chat Completions service

# [agent.claude-free]                   # a program for a pane, with its own
# title = "Claude Code (free)"          # environment; see "Agent profiles"
# command = ["claude"]
# env = { ANTHROPIC_BASE_URL = "http://localhost:20128", ANTHROPIC_AUTH_TOKEN = "$secret:omniroute" }

# [role.reviewer]                       # a role for a new agent; see "Roles"
# instructions = "Review the diff. Report findings."
# permission_mode = "plan"              # enforced by Claude Code: read-only
```

To load project skills in a native Snow Claude Code connection, add the
project folder's absolute path to `[chat] claude_skill_projects` and restart
Snow. Use only folders whose skill instructions you trust. For each new
Claude process, Snow stages that folder's `.claude/skills` as a temporary
plugin. It keeps project settings disabled and removes hooks and tool
pre-approvals from the staged skill metadata. The skills in the project stay
editable. Loading the updated files requires a new Claude process.

After the first normal turn, use `/skill:<folder-name>` (or the skill's
frontmatter name) in an idle Claude chat. Snow sends the namespaced command
when the live runtime advertises it as invocable. Skill loading in WSL is
unavailable. The Skills pane can still list and copy skills for WSL folders.


Actions for `[keys.bind]`: `split-right`, `split-down`, `new-window`,
`new-claude`, `new-agent`, `new-chat` (no key by default), `open-pane`, `layout-picker`,
`next-window`, `prev-window`, `select-window-0` to `select-window-9`,
`rename-window`, `close-pane`, `close-window`, `zoom`, `even-out`,
`focus-left`/`right`/`up`/`down`, `resize-left`/`right`/`up`/`down` (by 1),
`resize-left-5` and the others (by 5), `copy-mode`, `sessions`,
`choose-agent`, `inbox`, `command-prompt`, `detach`, `send-prefix`.

A mistake in the file stops Snow with the line and the setting at fault.
`/theme` on the home page, or `theme` in `Ctrl+b :`, changes `[theme] name`
for you, and every open Snow window follows within two seconds.

## Saved sessions

Snow saves each session to `~/.snow/sessions/` so it survives a reboot or a
server restart: its windows, layout, each pane's shell and folder, and the
last 2,000 lines of each pane's output. Opening a saved session on the home
page starts fresh shells in the same places, below the saved output. On
Windows, the shell clears the screen as it starts, so the saved output is
one page up: scroll with the mouse wheel or use copy mode.

Saved output can include anything a program printed, such as tokens or
passwords. The folder is readable only by you, and a session's file stays
until the session is killed. To save less, set `[sessions] lines = 0` (only
the layout and folders) or `save = false`.

A WSL pane that ends because WSL stopped (`wsl --shutdown`) stays on screen;
press `r` in it to start it again in the same folder.

A saved file that cannot be read moves to `~/.snow/sessions/broken/`, and
the home page says so.

## Updating

Run `snow update` from your terminal to install the latest stable release over
your standalone copy. Snow verifies the release checksum before it replaces
the executable. On startup, Snow checks GitHub in the background and shows a
hint on the home page when there is a newer release. It caches the check for
one day.
Install a release that includes the command to start using it. For package
installs, use your package manager. For source builds, use the rebuild steps
above.

After an update, the server from the old version may still be running. A
newer `snow` notices and asks to restart it; the server saves its sessions
first, and they come back as saved sessions. Programs running in them stop.

## License

MIT

### Editing in the viewer

Use Vim motions in normal mode. Press `i` to insert text and Escape to return to normal mode. Use `:w` to save, `:wq` to save and close, or `:q!` to discard your edits. The viewer edits UTF-8 text files up to 512 KiB with consistent line endings.

Snow checks the original file hash immediately before replacing the file. If the file changed, the save stops and your edits stay in the viewer. Use `:e!` to discard them and load the disk version. Snow serializes saves from its own clients. An external program can still write between the final hash check and the filesystem rename.
