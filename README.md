# shellrecap

Your year in the terminal. shellrecap is an interactive TUI that reads your shell history and turns
it into insights about how you work, plus a Spotify-Wrapped style recap of your year.

https://github.com/user-attachments/assets/705de596-6f7d-416b-80a3-3867cfa48cde

## Table of Contents
- [Features](#features)
- [Installation](#installation)
  - [Pre-built Binaries](#pre-built-binaries)
  - [Quick Install Script](#quick-install-script)
  - [Go Install](#go-install)
  - [Manual Installation](#manual-installation)
- [Supported Shells](#supported-shells)
  - [macOS](#macos)
  - [Windows and WSL](#windows-and-wsl)
- [Configuration](#configuration)
- [Usage](#usage)
- [Themes](#themes)
- [Share Your Recap](#share-your-recap)
- [Development](#development)
- [Troubleshooting](#troubleshooting)
- [Contributing](#contributing)
- [License](#license)

## Features
- Shell history analysis for bash, zsh, fish, PowerShell, cmd and Nushell, on Linux, macOS, Windows and WSL
- Tech stack detection
- Productivity metrics
- Work pattern analysis
- Tool usage statistics
- A yearly recap with ASCII animations, a heatmap of every day of your year and optional AI-written slides
- Themes that match your terminal, whether it's dark, pitch black, light or Ubuntu purple
- Share your recap as animated GIFs and pictures in one keypress

## Installation

### Pre-built Binaries

Download the latest release for your platform:

| Platform | Architecture | Download Link |
|----------|-------------|---------------|
| Linux    | amd64       | [Download](https://github.com/ksauraj/shellrecap/releases/latest/download/shellrecap-linux-amd64) |
| Linux    | arm64       | [Download](https://github.com/ksauraj/shellrecap/releases/latest/download/shellrecap-linux-arm64) |
| macOS    | amd64       | [Download](https://github.com/ksauraj/shellrecap/releases/latest/download/shellrecap-darwin-amd64) |
| macOS    | arm64       | [Download](https://github.com/ksauraj/shellrecap/releases/latest/download/shellrecap-darwin-arm64) |
| Windows  | amd64       | [Download](https://github.com/ksauraj/shellrecap/releases/latest/download/shellrecap-windows-amd64.exe) |
| Windows  | arm64       | [Download](https://github.com/ksauraj/shellrecap/releases/latest/download/shellrecap-windows-arm64.exe) |

### Quick Install Script

#### Linux/macOS (One-line installer)

Installs the right binary for your system into `~/.local/bin` and starts it. It works in WSL and
in Git Bash on Windows too, where it installs into `~/bin`.

```bash
curl -fsSL https://raw.githubusercontent.com/ksauraj/shellrecap/master/setup.sh | bash
```

#### Windows (PowerShell)

Installs `shellrecap.exe` into `%LOCALAPPDATA%\Programs\shellrecap` and starts it. Works in
Windows PowerShell and PowerShell 7.

```powershell
irm https://raw.githubusercontent.com/ksauraj/shellrecap/master/setup.ps1 | iex
```

#### Using wget
```bash
wget -qO - https://raw.githubusercontent.com/ksauraj/shellrecap/master/setup.sh | bash
```

Both scripts check the download against the release's `checksums.txt` before installing it, and
refuse to install a binary that doesn't match. If the folder isn't on your `PATH` yet, they print
the line to add, rather than changing your shell's files. Set `SHELLRECAP_INSTALL_DIR` to install
somewhere else, or `SHELLRECAP_NO_RUN=1` to install without starting it.

### Go Install

```bash
go install github.com/ksauraj/shellrecap/cmd/shellrecap@latest
```

### Manual Installation

```bash
# Linux/macOS
wget https://github.com/ksauraj/shellrecap/releases/latest/download/shellrecap-$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
chmod +x shellrecap-*
./shellrecap-*

# Windows PowerShell
Invoke-WebRequest -Uri "https://github.com/ksauraj/shellrecap/releases/latest/download/shellrecap-windows-amd64.exe" -OutFile "shellrecap.exe"
```

Every release has a `checksums.txt` with the SHA-256 of each binary. To check a download yourself:

```bash
curl -fsSLO https://github.com/ksauraj/shellrecap/releases/latest/download/checksums.txt
sha256sum --ignore-missing -c checksums.txt   # shasum -a 256 --ignore-missing -c on macOS
```

## Supported Shells

shellrecap reads every shell history it finds and shows them together.

| Shell       | History it reads                                                     | Times saved                        |
|-------------|----------------------------------------------------------------------|------------------------------------|
| bash        | `~/.bash_history`, or where your config sets `HISTFILE`              | When `HISTTIMEFORMAT` is set       |
| Atuin       | `atuin history list`, when Atuin is installed                        | Always                             |
| zsh         | `~/.zsh_history`, `~/.histfile`, `~/.zhistory`, the same in `$ZDOTDIR`, or where your config sets `HISTFILE` | With `EXTENDED_HISTORY` |
| fish        | `~/.local/share/fish/fish_history`                                   | Always                             |
| PowerShell  | PSReadLine's history: `%APPDATA%\Microsoft\Windows\PowerShell\PSReadLine` on Windows, `~/.local/share/powershell/PSReadLine` elsewhere | Never |
| cmd         | Clink's history, `%LOCALAPPDATA%\clink\clink_history`               | With `clink set history.time_stamp save` |
| Nushell     | `history.txt` in Nushell's config folder                             | Never in the default text format   |

If you use [Atuin](https://atuin.sh), shellrecap reads its history too, with the time of every
command, by running `atuin history list` on your machine. Commands both Atuin and a shell saved are
counted once, and untimed shell history takes Atuin's times, so bash without `HISTTIMEFORMAT` still
gets a full Recap. Commands from other machines that Atuin synced are left out, since the Recap is
this machine's, and commands only Atuin has are listed as `atuin`. Set `SHELLRECAP_NO_ATUIN=1` to
leave it out.

Times are what the Recap's year, the hours you work and your streaks come from. History without
them still counts toward everything else, and the Recap covers all of it when none of your history
has times. To start saving them, press `T` in the app or run:

```bash
shellrecap setup
```

It shows the lines it would add to which file, `~/.zshrc` or `~/.bashrc` (`~/.bash_profile` on
macOS, or the `.bash_login` or `.profile` you already have), and only adds them once you say yes.
It only adds what's missing, never changes anything else, and marks the lines `# Added by
shellrecap`. The history sizes are only ever raised: a larger or unlimited size you set anywhere is
kept, since lowering one would cut off your oldest history. To do it yourself:

```bash
# bash: add to ~/.bashrc
export HISTTIMEFORMAT='%F %T '
HISTSIZE=50000
HISTFILESIZE=50000
# zsh: add to ~/.zshrc
setopt EXTENDED_HISTORY
HISTSIZE=50000
SAVEHIST=50000
```

```bat
:: cmd with Clink
clink set history.time_stamp save
```

The Shell Configuration card in the Overview also reads each shell's aliases, environment variables
and plugins: from `~/.bashrc` and the like, PowerShell's profile (`Set-Alias`, one-line functions,
`$env:` and `Import-Module`), Nushell's `config.nu` and `env.nu`, and Clink's scripts.

A `HISTFILE` or `ZDOTDIR` set in `~/.zshenv`, `~/.zshrc`, `~/.bashrc` and the like is followed, as
long as it's a plain path: `~`, `$HOME`, `$ZDOTDIR` and the `XDG_*_HOME` folders are understood,
one worked out by running a command isn't.

### macOS

The zsh that comes with macOS doesn't save times and keeps only your last 1,000 commands, so a
Mac that was never set up gets a short Recap of all its history, without the heatmap, the hours
you work or streaks. Press `T` in the app, or run `shellrecap setup`, and next year's Recap has
everything. Oh My Zsh and Prezto already do this. On macOS your choices are saved in
`~/Library/Application Support/shellrecap` and AI slides are cached in
`~/Library/Caches/shellrecap`. Sharing uses the clipboard, browser and Finder that come with
macOS, so there's nothing else to install.

### Windows and WSL

On Windows, shellrecap reads:

- **PowerShell**: Windows PowerShell and PowerShell 7 share their history, including the history
  from VS Code's PowerShell terminal. The profile is found in your Documents folder, even when
  OneDrive has moved it.
- **cmd**: cmd forgets its history when you close it. [Clink](https://chrisant996.github.io/clink/)
  saves it, and shellrecap reads Clink's history.
- **Git Bash**, **MSYS2** and **Cygwin**: their bash and zsh history.
- **Nushell**: from `%APPDATA%\nushell`.
- **WSL**: the bash, zsh and fish history of every WSL distro, shown as `bash (WSL)` and so on. A
  distro that isn't running is started to read it, which can take a few seconds.

Run inside WSL, shellrecap reads your Linux history as usual, and also the Windows side's
PowerShell, cmd and Git Bash history, shown as `bash (Windows)` and so on. Share images are saved
to your Windows Pictures folder, so you can post them from your browser, and the clipboard and
file manager are Windows'.

Commands are matched the way Windows runs them: `git.exe`, `Git` and
`& "C:\Program Files\Git\cmd\git.exe"` all count as `git`.

The auto theme follows the classic console's colors, like Windows PowerShell's blue. Windows
Terminal doesn't report its background color, so pick a theme with `t` there if dark doesn't suit
your color scheme. Your choice is remembered.

### Updating

The app's header says when a new release is out. To update, run the install script again, or
`go install github.com/ksauraj/shellrecap/cmd/shellrecap@latest`. To find out, the app asks GitHub
for the latest release's version at most once a day; the request carries only shellrecap's own
version, and nothing is downloaded or run. Set `SHELLRECAP_NO_UPDATE_CHECK=1` to turn it off.

## Configuration

### Build from Source

Requirements:
- Go 1.25 or higher
- A Gemini and/or Groq API key (optional, for the AI-written slides)

```bash
# Clone repository
git clone https://github.com/ksauraj/shellrecap.git
cd shellrecap

# Build, optionally compiling in API keys
make build
make build GEMINI_API_KEY=your_gemini_key GROQ_API_KEY=your_groq_key

# Or using go build directly
go build ./cmd/shellrecap
```

Keys compiled in are sealed first, so they aren't stored in the binary as plain text where
`strings` or a key-scanning bot would find them, and `make` doesn't print them. To build
with keys without `make`, seal each one with `internal/secret/sealkey`, which reads the key from
the environment variable you name:

```bash
pkg=github.com/ksauraj/shellrecap/internal/ai
go build -ldflags "-s -w -X $pkg.geminiAPIKey=$(go run ./internal/secret/sealkey GEMINI_API_KEY) \
  -X $pkg.groqAPIKey=$(go run ./internal/secret/sealkey GROQ_API_KEY)" ./cmd/shellrecap
```

Sealing is obfuscation, not encryption: shellrecap has to read its own keys, so a determined
person can still dig them out of a binary. Give keys you ship spending limits or quotas.
A key compiled in as plain text is ignored.

### AI slides (optional)

The Recap view is computed locally from your history. With an API key it also gets a few
AI-written slides (persona, roast, superpower and forecast).

What's sent to the AI is a short summary of counts: your top programs and git subcommands,
languages, tools, typos, and when in the day and week you're busiest. Never sent:

- Command lines, arguments, file names, paths or directories
- Your user name, host name, environment variables or the dates you ran things
- Names that could be private even as a program name: anything that looks like a token or
  key (`ghp_…`, `sk-…`, `AIza…`), a host name, a long random string or number, or one of
  your own scripts (`deploy-acme.sh`)

#### Use your own API key

Press `a` in the app to open the **Advanced** panel, pick Gemini or Groq, press `Enter` and paste
your key. It's checked, saved and used straight away. Both are free:

**Gemini**
1. You need a Google account. A personal Gmail works; on a work or school account, the admin
   may have turned AI Studio off.
2. Open [aistudio.google.com/apikey](https://aistudio.google.com/apikey) and sign in. Accept
   the terms the first time.
3. Click **Create API key**. AI Studio makes a Google Cloud project for it, so you don't need to
   set up Google Cloud yourself, or billing for the free tier. If you already use Google Cloud,
   you can pick one of your projects instead.
4. Copy the key. It starts with `AIza`.

The free tier isn't offered in every country; where it isn't, turn on billing for the project.
On the free tier, Google may use what's sent to improve its products.

**Groq**
1. Sign up at [console.groq.com](https://console.groq.com) with your email, Google or GitHub
   account. No card is needed for the free plan.
2. Open [console.groq.com/keys](https://console.groq.com/keys) and click **Create API Key**.
3. Copy the key straight away, Groq only shows it once. It starts with `gsk_`.

Pasted keys are saved to `keys.json` next to your config (`~/.config/shellrecap` on Linux,
`~/Library/Application Support/shellrecap` on macOS),
readable only by you, and come first: then `GEMINI_API_KEY` / `GROQ_API_KEY`, then any key built
into shellrecap. Press `d` in the panel to remove a saved key.

shellrecap asks **Gemini** first and falls back to **Groq** if Gemini fails or has no key. Each
provider has a backup model for when its preferred one is overloaded. Both work on their free tiers.

| Provider | Models, in order                                | Free tier limits (per account)                         |
|----------|-------------------------------------------------|--------------------------------------------------------|
| Gemini   | `gemini-3.8-flash`, then `gemini-3.5-flash-lite` | See [Gemini API rate limits](https://ai.google.dev/gemini-api/docs/rate-limits) |
| Groq     | `qwen/qwen3.8-27b`, then `openai/gpt-oss-120b`   | 30 requests/min, 1,000 requests/day, 8K tokens/min, 200K tokens/day |

| Variable               | Description                                                      |
|------------------------|------------------------------------------------------------------|
| `GEMINI_API_KEY`       | Gemini API key, used when none was pasted in with `a`            |
| `GROQ_API_KEY`         | Groq API key, used when none was pasted in with `a`              |
| `GEMINI_MODEL`         | Gemini model to use when `--model` isn't given                   |
| `GROQ_MODEL`           | Groq model to use when `--model` isn't given                     |
| `SHELLRECAP_CACHE_DIR` | Where AI slides are cached, defaults to `~/.cache/shellrecap` on Linux and `~/Library/Caches/shellrecap` on macOS |
| `SHELLRECAP_SHARE_DIR` | Where share images are saved, defaults to a `shellrecap` folder in Pictures |
| `SHELLRECAP_CONFIG_DIR` | Where your theme and share choices are saved, defaults to `~/.config/shellrecap` on Linux and `~/Library/Application Support/shellrecap` on macOS |
| `SHELLRECAP_THEME`     | Color theme, like `--theme`                                      |
| `SHELLRECAP_BACKGROUND` | Your terminal's background color, like `#300a24`, for the `auto` theme |
| `SHELLRECAP_NO_UPDATE_CHECK` | Set to anything to stop the app checking for a new release     |

#### Use a local model

To keep even the summary on your machine, run a model locally with [Ollama](https://ollama.com),
LM Studio, llama.cpp or anything else with an OpenAI-compatible API, and tell shellrecap where it
is. Then it's the only one asked: if it's down, there are no AI slides rather than the summary going
to Gemini or Groq. Its first model is used unless you name one:

```bash
export SHELLRECAP_AI_URL=http://localhost:11434/v1   # Ollama; LM Studio is http://localhost:1234/v1
export SHELLRECAP_AI_MODEL=llama3.2                  # optional
shellrecap                                           # or: shellrecap --provider local
```

`SHELLRECAP_AI_URL` can point at a hosted OpenAI-compatible API too, with its key in
`SHELLRECAP_AI_KEY`. It has to use `https` unless it's on this machine, so the summary and key never
cross the network in the clear, and redirects aren't followed, so the key only goes where you said.

AI slides are cached per year and per model, so the AI isn't called on every launch. Cached
slides are reused as long as your stats are unchanged, or for up to a week while your command
count stays within 10% of when they were generated. Press `r` to re-read your history and
regenerate them. Each AI slide says which model wrote it and how long it took.

## Usage

### Basic Usage
```bash
shellrecap
```

### Command Line Options
| Flag                  | Description                                                        |
|-----------------------|--------------------------------------------------------------------|
| `--provider <name>`   | `auto` (default: a local model if set up, then Gemini, then Groq), `local`, `gemini` or `groq` |
| `--model <model>`     | Model to use with `--provider`, e.g. `openai/gpt-oss-20b`          |
| `--no-cache`          | Always ask the AI for fresh slides                                 |
| `--theme <name>`      | Color theme: `auto`, `dark`, `black`, `light` or `terminal`        |
| `--demo`              | Show a made-up year instead of your history, to try it out         |
| `--year <year>`       | Recap another year, like `--year 2025`                             |
| `--version`           | Print the version                                                  |

```bash
# Compare providers and models
shellrecap --provider groq --no-cache
shellrecap --provider groq --model openai/gpt-oss-20b --no-cache
shellrecap --provider gemini --model gemini-3.5-flash-lite --no-cache
```

No history yet, or want screenshots that show nobody's real commands? `shellrecap --demo` shows a
made-up developer's year, the same every time, and `shellrecap share --demo` makes images of it
(named `shellrecap-demo-…`, so they never replace yours). The demo never asks the AI for slides.

### Navigation Keys
| Key                       | Action                                         |
|---------------------------|------------------------------------------------|
| `Tab` / `Shift+Tab`       | Next / previous view                           |
| `1`-`5`                   | Jump to a view                                 |
| `←/→`                     | Change slides in Recap, switch views elsewhere |
| `↑/↓`, `PgUp/PgDn`, mouse | Scroll the current view                        |
| `g` / `G`                 | Jump to top / bottom                           |
| `Space`                   | Pause / resume slide autoplay in Recap         |
| `s`                       | Share your recap                               |
| `a`                       | Advanced: paste your own Gemini or Groq API key |
| `T`                       | Start saving when each command ran              |
| `t`                       | Switch to the next color theme                 |
| `r`                       | Re-read history and regenerate AI slides       |
| `q`                       | Quit application                               |

### Available Views
1. **Overview**: General statistics
2. **Tech Profile**: Technical expertise analysis
3. **Work Patterns**: Productivity patterns
4. **Tool Usage**: Developer tools usage
5. **Recap**: Your year in the terminal: top commands, peak hours, git story, stack, new tools, typos,
   how it compares with the year before, the badges you earned, aliases that would save you
   keystrokes, and your persona

### Tab completion

`shellrecap completion` prints completions for your shell, made from shellrecap's own flags. Add
the line for your shell to its startup file:

```bash
source <(shellrecap completion bash)                               # ~/.bashrc
source <(shellrecap completion zsh)                                # ~/.zshrc
shellrecap completion fish | source                                # ~/.config/fish/config.fish
shellrecap completion powershell | Out-String | Invoke-Expression  # $PROFILE
```

### Your numbers as text or JSON

`shellrecap stats` prints your Recap's numbers, and `shellrecap stats --json` prints them as JSON,
for a dotfiles README, a script or a dashboard. Like the images, they leave out names that could be
private and any programs you hide. It takes `--year`, `--hide` and `--demo` too.

```bash
shellrecap stats --json | jq '.top_programs[0]'
```

## Themes

shellrecap picks its colors to suit your terminal. Press `t` to try the next theme; your choice is
remembered.

| Theme      | What it looks like                                                                  |
|------------|-------------------------------------------------------------------------------------|
| `auto`     | The default. Reads your terminal's background color and blends every grey from it, so it fits any color scheme, like Ubuntu's purple. Accents are adjusted until they're easy to read. |
| `dark`     | Muted accents on neutral greys                                                      |
| `black`    | A little more contrast, for pitch-black terminals and OLED screens                  |
| `light`    | Deeper accents on pale greys, for light terminals                                   |
| `terminal` | Your terminal's own 16 colors. Used by `auto` when the terminal can't show more     |

Most terminals report their background color. If yours doesn't and `auto` looks off, tell it the
color, or pick a theme:

```bash
SHELLRECAP_BACKGROUND='#300a24' shellrecap   # the auto theme, for this background
shellrecap --theme light                     # or SHELLRECAP_THEME=light
```

## Share Your Recap

Press `s` in the app, or run `shellrecap share`, and your recap is saved as GIFs and pictures:

| File                                   | What it is                                           | Best for                     |
|----------------------------------------|------------------------------------------------------|------------------------------|
| `shellrecap-2026-recap.gif`            | Every Recap slide, animated, under 1 MB              | X, Discord, Reddit, Slack    |
| `shellrecap-2026-tour.gif`             | Every tab, then the Recap slides, animated           | X, Discord, Reddit, Slack    |
| `shellrecap-2026-recap.mp4`            | The Recap slides as a 1080p video, with ffmpeg       | Instagram, LinkedIn, TikTok  |
| `shellrecap-2026-poster.png`           | A one-image summary poster                           | X, LinkedIn, Bluesky         |
| `shellrecap-2026-overview.png` and the other tabs | A picture of each tab                     | Posts with several pictures  |
| `shellrecap-2026-slide-01.png` and on  | A picture of each Recap slide (off by default)       | Carousels                    |

They're saved to a `shellrecap` folder in your Pictures folder and the poster is copied to your
clipboard. Pick X, Bluesky or LinkedIn in the share menu to open a new post with a caption ready,
then paste or drag in the image. Nothing is uploaded until you post it yourself.

The images show program names, subcommands like `git commit` and counts, never full command lines
or your alias definitions. Names that could be private are left out, the same ones that are never
sent to the AI: your own scripts like `./deploy-acme.sh`, host names and anything that looks like a
token. They still count toward your totals. To keep a tool out too, like one from work, list it
under **Hide programs**; AI slides that mention it are left out as well.

Press `c` in the share menu to customize what's created:

| Option        | Choices                                                                         |
|---------------|---------------------------------------------------------------------------------|
| Images        | Any of the Recap GIF, tour GIF, video, poster, tab pictures and slide pictures  |
| AI slides     | Include the AI-written slides or leave them out                                 |
| GIF size      | `standard` (1280x720) or `small` (960x540), both landscape                      |
| Picture shape | `landscape` (1920x1080, the default), `portrait` (1080x1350), `story` (1080x1920) or `square` (1080x1080) |
| Image theme   | `dark`, `black` (pitch black) or `light`                                        |
| Hide programs | Programs to keep out of every image, like `kubectl, az`                         |

Your choices are saved in `~/.config/shellrecap/config.json` on Linux
(`~/Library/Application Support/shellrecap/config.json` on macOS,
`%APPDATA%\shellrecap\config.json` on Windows) and used by `shellrecap share` too. Set
`SHELLRECAP_CONFIG_DIR` to keep them somewhere else.

The video needs [ffmpeg](https://ffmpeg.org) (`brew install ffmpeg`, `sudo apt install ffmpeg`,
`winget install ffmpeg`). Without it, everything else is still made and you're told how to get the
video too.

On Linux, copying to the clipboard needs `wl-copy` (Wayland) or `xclip` (X11). Without them, or
over SSH, the images are still saved.

```bash
shellrecap share                          # save the images and print links to post them
shellrecap share --out ~/Desktop          # save them somewhere else
shellrecap share --only recap-gif,poster  # just these: recap-gif, tour-gif, video, poster, tabs, slides
shellrecap share --shape story --theme light --gif-size small
shellrecap share --no-ai                  # leave out the AI-written slides
shellrecap share --hide kubectl,az        # keep these programs out of the images
shellrecap share --demo                   # images of the made-up demo year
shellrecap share --year 2025              # last year's recap
```

## Development

### Setup Development Environment
```bash
# Clone repository
git clone https://github.com/ksauraj/shellrecap.git
cd shellrecap

# Install dependencies
go mod download

# Run tests
make test

# Build and run
make run
```

## Troubleshooting

### Common Issues

1. **Permission Denied**
```bash
chmod +x shellrecap
```

2. **Binary Not Found**
The install script prints the line that puts its folder on your `PATH`. For the default folder:
```bash
export PATH="$HOME/.local/bin:$PATH"
```

3. **macOS: "Apple could not verify shellrecap"**
A binary downloaded with a browser is quarantined, and shellrecap isn't notarized. The install
script takes care of it. For a download of your own, clear the quarantine, or allow it under
System Settings → Privacy & Security → Open Anyway:
```bash
xattr -d com.apple.quarantine shellrecap-darwin-arm64
```

4. **Windows: no history found**
cmd doesn't save history unless [Clink](https://chrisant996.github.io/clink/) is installed. If
your PowerShell history is somewhere unusual, check where PSReadLine keeps it with
`(Get-PSReadLineOption).HistorySavePath`.

5. **Git Bash: the app doesn't respond to keys**
Run it as `winpty ./shellrecap.exe`, or from Git Bash inside Windows Terminal. The install script
does this for you.

6. **Where's the log?**
When something fails, like an AI provider or saving your share images, the details go to
`shellrecap.log` in the cache folder: `~/.cache/shellrecap` on Linux, `~/Library/Caches/shellrecap`
on macOS and `%LOCALAPPDATA%\shellrecap` on Windows. Only you can read it.

7. **API Key Issues**
Press `a` to paste a key and see which key each provider is using. Or set the keys at runtime,
or build with them:
```bash
export GEMINI_API_KEY=your_gemini_key GROQ_API_KEY=your_groq_key
make build GEMINI_API_KEY=your_gemini_key GROQ_API_KEY=your_groq_key
```

## Contributing

1. Fork the repository
2. Create feature branch (`git checkout -b feature/amazing-feature`)
3. Commit changes (`git commit -m 'Add feature'`)
4. Push to branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## License

Distributed under the MIT License. See `LICENSE` for more information.

## Author

**Ksauraj** - [GitHub](https://github.com/ksauraj)

Project Link: [https://github.com/ksauraj/shellrecap](https://github.com/ksauraj/shellrecap)
