# evoke chat

Compose `.evoke` files into a character and start an interactive conversation with a local LLM backend. Chat is a second output target built from the same resolved Evoke data as [`image`](image.md): the parser, selectors, and merge semantics are identical — only the compilation target differs.

```console
$ evoke chat <input>...
```

Inputs are classified and resolved exactly as in [`evoke image`](image.md#input-types) (selectors, local paths, `@namespace/name` registry references, literal prompts). The merged composition's persistent character declarations become the system prompt; the `CHAT` declaration selects the model, sampling, and conversation policy.

The shipped [`examples/chat.evoke`](https://github.com/jesse0michael/evoke/blob/main/examples/chat.evoke) is a self-contained basic assistant — start there:

```console
$ evoke chat chat
```

Because Evoke composes files rather than referencing them, a `CHAT` pipeline can be reused across characters and scenes. A pipeline you author (say `roleplay`) supplies only the model and sampling, while character and scene files supply the rest:

```console
$ evoke chat roleplay yasmin beach
```

- `roleplay` carries the `CHAT` declaration (model, context size, sampling).
- `yasmin` supplies identity, personality, and backstory.
- `beach` supplies the starting `SCENARIO` (its `ENVIRONMENT`/`APPAREL` are for image generation and are ignored by chat).

## Backends

Two runtimes are supported, selected by the `backend` setting on the `CHAT` declaration:

| `backend` | binary | model reference |
| --- | --- | --- |
| `llama.cpp` (default) | `llama-server` | a GGUF file name |
| `mlx` | `mlx_lm.server` | a model directory or a Hugging Face repo id |

The binary must be installed and on your `PATH`, or named by `chat.executable` in settings.

### Evoke starts the backend, or connects to a matching one

When the configured endpoint is free, Evoke **starts** the backend for the session: it launches the binary as a child process with the resolved model and runtime settings, waits for it to report healthy, talks to it, and **shuts it down when the session ends** — on interrupt, EOF, or error. It never leaves a process it started running.

When something is already listening, Evoke asks it what it loaded rather than refusing outright. Both runtimes serve several conversations at once — `llama-server` runs 4 slots by default over a unified KV cache, and `mlx_lm.server` batches concurrent requests — so a second terminal against the same model needs no second copy of the weights in memory.

**A backend serving the same model is used as is**, and Evoke does not shut it down on exit, because it did not start it:

```console
$ evoke chat roleplay yasmin
Using the llama.cpp backend already running at 127.0.0.1:8080 (mistral-nemo)
Character: Yasmin
Backend:   llama.cpp (already running)
```

**Anything else is your decision.** Evoke prints what does not match and asks:

```console
A llama.cpp backend is already running at 127.0.0.1:8080 but does not match this chat:
  - it has /models/other.gguf loaded
llama-server serves the model it was launched with and ignores the model named in a request, so the replies would come from that model rather than this character's.
Connect anyway? [y/N]:
```

The default is no. **A non-interactive run is never asked** — it gets the same refusal with the reason included, so a script can neither hang on a prompt nor silently talk to the wrong model.

Two things are checked, and what a mismatch costs differs by runtime:

| check | how it is known | what connecting anyway does |
|:--|:--|:--|
| model | llama.cpp: `model_path` from `/props`. mlx: its `--model`, which `/v1/models` appends only when that was a local path — a server started from a Hugging Face repo id reports nothing, and Evoke says so rather than guessing. | **llama.cpp:** it serves the model it launched with and *ignores* the model named in a request, so you would silently be talking to that one. **mlx:** it loads the model named in each request, so yours would load and evict the resident one. |
| context | llama.cpp: `default_generation_settings.n_ctx` from `/props`. mlx: nothing to check — MLX takes no context cap. | Evoke's history budget would promise a window the backend does not have, and the backend would discard turns the sliding window still counts. |

If what holds the port is not that backend at all, it is still a plain error — the mlx probe rejects a `llama-server` even though both answer `/v1/models`.

Starting the process is still what makes a composition reproducible when Evoke does start it: every setting the `CHAT` declaration names is true of the running backend by construction, including the launch-time ones a request cannot carry (`context_window` → `--ctx-size`, `gpu_layers` → `-ngl` on llama.cpp). Connecting to a server it did not start trades that guarantee for what the backend will report about itself — which is why the model and context are verified, and why anything unverifiable is a question rather than an assumption.

### MLX notes

`mlx_lm.server` has no context-size or GPU-offload flag — MLX uses unified memory and takes no context cap. So `gpu_layers` is reported as having no effect, and `context_window` remains a purely Evoke-side history budget. This is also why mlx is the runtime with the least at stake in connecting to a running server: its launch arguments are only `--model`, `--host`, `--port` and an optional `--prompt-cache-bytes`, and every sampling setting (`temperature`, `top_p`, `max_output_tokens`, `repeat_penalty`, `thinking`) travels in each request. Two chats with entirely different sampling profiles share one server correctly.

Its `/health` also answers `200` immediately, before any model is loaded. An MLX backend is therefore "ready" as soon as the port serves, and the model load lands on your first turn.

`mlx_lm.server` defaults `temperature` to **0.0** where `llama-server` defaults to 0.8, so a `CHAT` declaration that sets no `temperature` samples greedily on MLX and not on llama.cpp. Evoke sends nothing when the setting is absent — each backend applies its own default — so set `temperature` explicitly on any character meant to read the same on both.

### Knowledge retrieval needs an embedding server

A `KNOWLEDGE` declaration embeds your message on every turn, so an ollama-compatible endpoint has to be up for the whole session. Evoke checks `chat.embed_url` when it opens the knowledge bases and starts `ollama serve` if nothing answers a loopback address, keeping it alive until the chat ends and stopping it only if it started it. The embedding model must already be pulled; the error names the command when it is not. See [`evoke knowledge`](knowledge.md#the-embedding-service).

### Reasoning models

A reasoning model emits its chain of thought on a separate channel and only then answers. With a small `max_output_tokens` it can spend the entire budget thinking and return **no content at all**, so set `thinking` on the `CHAT` declaration:

```text
CHAT
    backend = mlx
    model = mlx-community/Qwen3.5-9B-4bit
    thinking = off
```

`thinking` travels in each request rather than on the launch command, so it is a per-character setting. Left unset, the backend's own default applies. When a reply arrives with no content, Evoke reports why rather than printing a blank turn.

## Prompt compilation

The compiler renders resolved declarations into a deterministic prompt, and separates permanent facts from the opening scene:

- **System prompt (persistent):** `NAME`, `CHARACTER`, `PERSONALITY` (positive traits, plus a "traits to avoid" line from the `!` channel), `BACKSTORY`, and any free-text lines on the `CHAT` block. This carries only what is true for the whole conversation, so re-sending it every turn never re-asserts a scene.
- **Opening turn (seeded once):** `SCENARIO` is framed as the first user turn — the character responds to it — instead of living in the always-resent system prompt. The scene sets the stage, then ages out of the context window naturally rather than being repeated on every request.
- **Excluded:** `APPEARANCE`, `APPAREL`, and `ENVIRONMENT` are image-generation concerns and do not enter the chat prompt at all; likewise image-only content (`PROMPT`, `IMAGE`, `LORA`, `DETAILER` and sampler settings). `VOICE` is also excluded — it describes how the character sounds, which no target reads yet; speech habits a text model can act on belong in `PERSONALITY` or the `CHAT` instructions.

When a `SCENARIO` is present the character speaks first (its response to the seeded scene); otherwise the user sends the first message.

## Configuration

The `model` in a `CHAT` declaration names a model the way a `checkpoint` names one in an `IMAGE` declaration. Evoke resolves it against the model directories configured in **trusted local settings** (`~/.evoke/settings.json`), so a portable `.evoke` file names the model, never a machine path:

```json
{
  "chat": {
    "executable": "llama-server",
    "host": "127.0.0.1",
    "port": 8080,
    "model_paths": [
      "~/.localai/models"
    ]
  }
}
```

- **`model`** (in the `.evoke` file) → what counts as a match depends on the backend:
    - **llama.cpp** → a GGUF file name. Evoke searches each `model_paths` directory — first as a direct (or relative) path, then **recursively by file name**, so a nested layout like `…/MN-Violet-Lotus-12B.Q4_K_M/MN-Violet-Lotus-12B.Q4_K_M.gguf` resolves from just `MN-Violet-Lotus-12B.Q4_K_M.gguf`. The `.gguf` extension is optional.
    - **mlx** → a model *directory* under `model_paths`, or a Hugging Face repo id such as `mlx-community/Qwen3-8B-4bit`, which `mlx_lm` downloads on demand. A local directory wins when both would match.
    - Not found → a clear error at startup listing what was searched.
- **`model_paths`** → directories that hold your models (like ComfyUI's models directory). `~` is expanded.
- **`executable`** → the backend binary. Optional; defaults to `llama-server` or `mlx_lm.server` for the selected backend. It is a single setting, so set it only when overriding the default for the backend you use.
- **`host` / `port`** → the loopback endpoint Evoke binds the backend to. Optional; default `127.0.0.1:8080`.

Runtime settings that shape the launch (`context_window`, `gpu_layers`) live in the portable `CHAT` declaration, since they describe the character's needs, not the machine.

## Context management

The conversation history is bounded by a deterministic token-budgeted sliding window:

```text
input budget = context_window − max_output_tokens − safety_margin
```

The system prompt is always pinned and the newest user message is always kept. When a request would exceed the budget, the oldest **complete** user/assistant pairs are dropped first (never half a pair). Every request begins `system → user → …`, so it satisfies strict-alternation chat templates. If the pinned prompt plus the newest message still cannot fit, the command reports a clear error rather than silently truncating.

Token counts are conservatively estimated (Evoke does not query the backend tokenizer), so `safety_margin` absorbs the slack.

### The prompt cache

Every request resends the whole retained history, and the backend keeps the model's state for recent prompts so it only has to read what is new since the last turn. On a large model that is the difference between a reply starting in a couple of seconds and one that waits while the entire conversation is read again — reading a prompt is far slower than writing a reply.

That cache lives in the backend's memory, so it is lost when the backend stops. The first turn after starting a chat reads the whole stored conversation, and every turn after it is fast.

`prompt_cache` on the `CHAT` declaration caps how much memory it may use:

```text
CHAT
    backend = mlx
    model = mlx-community/Qwen3-8B-4bit
    prompt_cache = 8GB
```

`mlx_lm.server` keeps up to ten prompts' state with **no byte limit**, and on a large model each can be gigabytes, so a long session can grow the cache until the machine swaps. `llama-server` caps it at 8 GiB on its own. Leave room for the model's weights plus the cap within the GPU's working set.

Two consequences of how the cache matches prompts are worth knowing. It matches from the start of the prompt, so once a conversation outgrows `context_window` and the oldest pair is dropped, every later request starts differently and is read in full — keep `context_window` above what a conversation actually reaches rather than lowering it to save time. And requests with a different system prompt, such as the [picture storyboard](#how-a-reply-becomes-a-picture), share nothing with the conversation's cache.

## Conversation memory

A conversation is remembered between runs. Repeat a command and it picks up where it left off:

```console
$ evoke chat girlfriend haley
...
You: see you tomorrow
Haley: can't wait!
^C

$ evoke chat girlfriend haley
Character: Haley
Backend:   llama.cpp (managed)
Model:     mistral-nemo
Context:   8192 tokens
Resumed:   14 stored turns
```

**The inputs alone are the key.** Editing a character file, adding a trait, swapping the model, or resolving a selector to a different file all continue the same conversation — what you typed is what you expect to resume. Only a different set of inputs starts a different conversation, and inputs are sorted before hashing, so `girlfriend haley` and `haley girlfriend` are the same thread.

Transcripts are stored one JSON file per conversation in `~/.evoke/sessions/`, named for the inputs that produced them:

```console
$ ls ~/.evoke/sessions
girlfriend+haley-4f2c81ae.json
roleplay+yasmin+beach-9b0d1c73.json
```

Memory lives here rather than in a `.evoke` file on purpose: a `.evoke` file is shareable and may be published to a registry, while your conversation with a character belongs to your invocation of it, not to the character.

The `/image` and `/comic` [picture setting](#pictures) is stored alongside the dialogue, with the outfit and setting the story has reached, so a resumed conversation is still drawing what it was. It is written the moment it changes rather than at the next turn, so setting it and quitting keeps it.

The dialogue is stored **verbatim**, not summarized. Nothing is lost to a summarization pass, and a transcript far longer than the context window is safe to restore — the [sliding window](#context-management) already decides how much of it a request carries, dropping the oldest complete pairs. What ages out of the window is still on disk.

The transcript is written after **every completed turn**, not at exit, so an interrupt has nothing to finish before the backend shuts down and an abrupt kill loses at most the turn in flight. Each write is renamed into place, so a transcript is never half-written. A failed write is reported as a warning and the conversation continues — durable memory is a convenience, not a precondition for talking.

Two ways to start over:

- **`/reset`** during a session clears the conversation and discards what was stored, then replays the opening scene. Quitting straight after a reset does not bring the old conversation back.
- **`--new`** starts a fresh conversation instead of resuming. The stored one is left intact until the new session has a turn of its own to replace it with, so `--new` followed by an immediate Ctrl-C changes nothing.

A resumed session does **not** replay the `SCENARIO` opening — the scene was set the first time, and the character's response to it is part of the restored transcript.

## Interface

On an interactive terminal, chat runs as a full-screen UI: a pinned header, a scrolling transcript, and a pinned `>` input line. The header names who you are talking to and lists the commands, and is chrome rather than log content — it stays put as you scroll and survives `/reset`:

```text
Yasmin · qwen3-8b-q4.gguf · 8192 ctx
/reset · /context · /image · /comic · /voice
────────────────────────────────────────────────────────
```

A resumed conversation opens on its own history, so you can scroll back through it. While a reply is generating, a spinner marks where it will appear in the log and the input line stays put — you can compose your next message, but **Enter is ignored until the reply resolves**. With streaming on, the reply's text replaces the spinner as it arrives; otherwise the reply appears once complete.

Scroll the transcript with **PageUp/PageDown/↑/↓** (and the **mouse wheel** on terminals that translate it to arrow keys for full-screen apps); it follows new replies only when you're already at the bottom, so scrolling up to re-read isn't interrupted. The mouse is not captured, so **click-drag to select and copy** works exactly as in a normal terminal.

**Tab** completes the command being typed, and after `/image` or `/comic` it completes tags from the index — including the part after a `+` in a selector like `gem+winter`. The completion shows as dimmed text after the cursor; **Ctrl-N/Ctrl-P** cycle through the alternatives when more than one matches.

The plain line-based interface is used automatically when output is piped or non-interactive, or when `--no-tui` is passed.

## Interactive commands

| Command | Effect |
|:--------|:-------|
| `/reset` | Clear the conversation, discard the [stored transcript](#conversation-memory), and replay the opening scene (the compiled character is kept; the character re-opens from the `SCENARIO`). |
| `/context` | Show retained turns, estimated input tokens, and the budget. |
| `/image [inputs]` | Draw every reply as [scene images](#scene-images), composed with these inputs, starting with the reply on screen. A bare `/image` turns it off. Turning it on turns `/comic` off. The setting is [remembered](#conversation-memory) with the conversation. |
| `/comic [inputs]` | Draw every reply as a lettered [comic page](#comic-pages), composed with these inputs, starting with the reply on screen. A bare `/comic` turns it off. Turning it on turns `/image` off. The setting is [remembered](#conversation-memory) with the conversation. |
| `/voice` | Toggle [spoken replies](#spoken-replies): on speaks the reply already on screen and every one after it; off stops speaking but leaves the backend running. The setting is [remembered](#conversation-memory) with the conversation. |

There is deliberately no quit command. Both interfaces end on interrupt (**Ctrl-C**), and the line interface also on EOF (**Ctrl-D**); either shuts the backend down cleanly and loses at most a reply still generating, since the [transcript is stored](#conversation-memory) after every completed turn. Slash commands are handled locally and never sent to the model.

## Pictures

Chat can draw every reply, in one of two modes: **scene images** with `/image`, or a lettered **comic page** with `/comic`. They are one feature — the same setting, the same storyboard, the same documents — and differ only in what is drawn at the end.

It is **off until you turn it on**, because nothing about a conversation says it wants pictures, and a generation spends GPU time on the ComfyUI backend. Naming inputs turns a mode on:

```text
> /image ill "solo, 1girl"
(image generation on: ill solo, 1girl)
```

The inputs are the whole setting, and a bare command turns its mode off. Only one mode is on at a time — turning one on turns the other off, so a reply is never drawn twice:

```text
> /comic ill "solo, 1girl"
(comic generation on: ill solo, 1girl · image generation off)
> /comic
(comic generation off)
```

The header shows what is set (`/comic - ill solo, 1girl`), so the setting steering every picture stays on screen. Each picture is one `evoke image` composition: the inputs you named, the `.evoke` files the chat resolved, and a small `.evoke` document written for that picture (see [below](#how-a-reply-becomes-a-picture)).

The inputs are where you steer the picture — a pipeline file, a shot file, a LoRA, an `x2` batch count: anything [`evoke image`](image.md) accepts. `IMAGE`, `LORA`, and `DETAILER` settings layer per key with the last writer winning, so a pipeline file you name here sets the sampler, while `NAME` stays singular and the character file's wins, which keeps the output directory named for the character. The chat's files are passed as the resolved **files**, not the selectors you typed: a selector re-resolved here could roll a different file than the one the character is being played from.

The setting is stored with the conversation, so resuming one opens with the same inputs already set — nothing is drawn on resume, since nothing new has been said; the next reply draws. `/reset` clears the dialogue but keeps the setting, and `--new` opens with pictures off. Changing the setting draws the reply already on screen again, so a new pipeline or shot file can be judged against the scene you are looking at rather than the next one.

### How a reply becomes a picture

A chat reply is narration — sentences, negation, emotion, everything an image prompt should not contain. So the reply is not the prompt. After each reply, chat asks the model one **storyboard** aside: a separate request, under its own system prompt, over the last few turns, that cuts the reply into pictures. Nothing about it is recorded — no turn is added, the stored transcript is untouched — because a question about the scene answered in the character's voice would change every reply after it. It is one request, answered in one pass, for both modes.

**The storyboard starts from the character's files.** The request carries what the composition already draws — the merged `APPEARANCE`, `APPAREL`, and `ENVIRONMENT`, defaults included — and the model works from it:

- **appearance** is reference. The files keep drawing it, so the storyboard does not restate it; a change the story makes for the moment (hair let down, wet hair) goes in that picture's tags.
- **apparel** and **environment** are a starting point the storyboard carries forward **complete**: the whole outfit and the whole setting, with only what the transcript changes applied — a jacket taken off, a move to another room. When nothing changed, they come back unchanged.

For each picture the storyboard returns an **action** — what is happening, as a short plain phrase ("she slides a manila folder across the desk toward you") — and **tags** for what is visible: expression, pose, hands, the objects involved, the light. The action leads the prompt: the character's files already describe how they look, so tags alone tend to draw a portrait, and the action is what the picture is for.

**The look carries on.** Where the story leaves the outfit and setting becomes the starting point for the next reply, and is stored with the conversation. A change made ten turns ago still holds, even though the storyboard only reads the last few; `/reset` returns to the character's files.

Each picture is written as a small `.evoke` document and passed to `evoke image` like any other file:

```evoke
PROMPT
    pov, upper body, she slides a manila folder across the desk toward you, desk, folder

APPAREL
    cream silk blouse
```

`APPAREL` and `ENVIRONMENT` appear in it only where the story has moved them away from the character's files. Unchanged, the files keep supplying them exactly as they would for `evoke image`; changed, the story's version is explicit and replaces the character's `?APPAREL` or `?ENVIRONMENT` default. The picture is a document rather than a [literal prompt](image.md#literal-prompts) on purpose: a literal claims to state its own clothing and place, so it suppresses those defaults even when it says nothing about either — and draws the character with nothing on.

`PROMPT` is always explicit, so a character's `?PROMPT` subject count drops out. Put one in the inputs when it matters, as in `/image ill "solo, 1girl"`; the matching `?!PROMPT` negative is untouched, since channels resolve separately.

Two limits follow from the format. An **explicit** `APPEARANCE` cannot be replaced, only added to, so a lasting change to how a character looks competes with the file rather than replacing it; a character meant to change should carry those traits as `?APPEARANCE`. And the story's outfit replaces an `?APPAREL` default but would only add to an explicit `APPAREL`, which is one more reason a character's outfit belongs in `?APPAREL`.

The storyboard is printed before anything is drawn, so a picture that came out wrong can be read back against what it was asked for. Apparel and environment are shown only where the story has changed them:

```text
scene 1/2: she hangs her coat by the door, doorway, rain, streetlight
scene 2/2: she sits on the couch, blanket, lamplight · apparel: grey sweater, jeans
image 1/2: ComfyUI accepted (status: 200 OK)
image 2/2: ComfyUI accepted (status: 200 OK)
```

### Scene images

With `/image`, a reply is usually one moment and one image. When it covers more than one thing happening — the action, the place, or the focus visibly changes — it becomes up to **three** images, all queued at once. Framing is left out of the storyboard: every image takes its framing from your composition (a character's `?PROMPT`, or a shot file in the inputs), so the moments differ in what is happening, not in the camera.

If the storyboard fails — the model answers in prose, or says nothing — the reply itself is drawn instead, in the look the story had reached, with the reason. No image at all is worse than a poor one. Generation is fire and forget: the conversation never waits on it, and the result arrives in the log whenever ComfyUI answers. Images land wherever `evoke image` puts them; browse them with `evoke view`. Their documents are kept in `~/.evoke/scenes/<character>/`.

### Comic pages

With `/comic`, the storyboard cuts the reply into **1 to 4 panels** the way a comic artist would: one per beat, favoring the moments where someone *does* something and the lines that matter most, and leaving out filler. A panel can be pure action with no words. On top of what every picture gets, a panel has:

- **a shot** — the framing. Wider framings that show the action and the place are preferred, and `close-up` is kept for reactions; a page where every panel has the same framing does not read as a comic. When a character does something to or toward you, the shot is your point of view (`pov`).
- **dialogue** — at most two pieces of lettering, each as speech, thought, or a narration caption.

**The words are abridged from the reply, never written.** A whole spoken paragraph does not fit a balloon, so the storyboard cuts each line to about fifteen words, marking a cut with "…", but it may only cut: every word of a balloon must appear in the reply, in the reply's order. A line that adds, changes, or reorders a word is dropped, as is one over twenty words, so a page never puts a line in the character's mouth that the conversation does not contain.

Chat waits for the panels, downloads them, lays them out, and letters them. The page is reported when it is written:

```text
panel 1: wide shot, she leans on the railing, railing, wind · caption "She leans on the railing..."
panel 2: close-up, she smirks, smirk · speech "You came."
comic: /path/to/output/comics/gem/20261129_211502.png
```

Pages go in a `comics/<character>/` directory inside the image output directory (`evoke settings set output_path`), so `evoke view` shows them with everything else. Without one, they go in `~/.evoke/comics/`. Each page is written next to a `.json` file that records the storyboard and the panel art, which is kept under `tmp/` there with each panel's `panel.evoke` (the viewer skips it — the backend's own copy is already in your output).

The layout follows the panel count and the art's shape. Wide art stacks into rows — two panels one over the other, three as a wide strip over a pair — and tall art sits side by side; four panels make two rows. Widths are uneven and gutters are tilted, alternating direction, so panels are slanted quadrilaterals rather than a ruled grid.

Balloons hang from the top corners of each panel, alternating left and right in reading order, each under half the panel's width so the top middle — usually the subject's face — stays clear. Lettering is one size across the page and shrinks only where a panel cannot fit its lines in the top 45% of its height; a line that still does not fit is not lettered.

A page costs one generation per panel plus the storyboard, so it arrives a while after the reply. The conversation never waits on it. If a panel fails, the page is drawn from the ones that worked, and the failure is reported. A storyboard that fails draws no page, since there are no panels to letter.

### What it costs

The storyboard is one short request at a low temperature with a capped output, and it runs while you are reading the reply — the backend is idle at that moment, and the conversation never waits on it. It carries **no seed**, which matters more than it looks: `mlx_lm.server` only batches a request into a generation already running when it has none, so a seed here would make the storyboard queue behind your next message instead of decoding alongside it.

## Spoken replies

Chat can speak every reply aloud as it arrives, through the same [`VOICE`/`AUDIO`](../file-format/declarations.md#voice) declarations [`evoke audio`](audio.md) reads. It is **off until you turn it on** with `/voice`, for the same reason scene images are: nothing about a conversation says it wants to be heard, and starting a second local model is not free.

```text
> /voice
(voice on)
```

```text
> /voice
(voice off)
```

Unlike `/image`, there is nothing to set — `/voice` is a bare toggle, because the speaker is a fact about the character (its `VOICE`/`AUDIO` declarations), not something the caller tunes per message. Turning it on speaks the reply already on screen immediately, the same way changing `/image`'s inputs redraws the current scene; turning it off does not stop the backend, only the speaking — see below.

The header shows the setting the same way `/image`'s does (`/voice` dim while off, highlighted while on), so it stays on screen rather than scrolling out of the log.

### A resident backend, not a one-shot process

`evoke audio` loads its model, writes one file, and exits — exactly right for speaking a single line, and wrong for a conversation that speaks every reply: paying a full model load on each turn would make every reply wait on it. So `/voice` instead launches [`mlx_audio.server`](https://github.com/Blaizzy/mlx-audio) once, the same lifecycle `evoke chat` already gives the LLM backend, and keeps it running until the session ends. Turning `/voice` off does not stop it — it idles, so turning voice back on later is instant rather than re-paying the model load.

The server ships behind mlx-audio's `server` extra, which the base install `evoke audio` needs does not pull in:

```bash
uv tool install --force "mlx-audio[server]" --prerelease=allow --python 3.12
```

Like `mlx_lm.server`, it answers immediately and loads the requested model on the first real request, so "voice on" means the backend is up, not that a model is already in memory — the first spoken reply pays that load.

A resumed conversation that was speaking reopens still speaking, acquiring the backend again at startup — the same way a resumed `/image` setting generates again without being asked twice.

### How a reply is spoken

Unlike scene images, the reply itself is the text spoken — there is no aside asking the model to restate it, since there is nothing to translate the way narration is translated into image tags. Speaking is fire and forget, exactly like image generation: the conversation never waits on it, and a failed take is reported as a line in the log rather than silently dropped.

The synthesized audio is written to a temporary file, played to completion, and deleted — nothing of a spoken reply is kept. A roleplay reply containing action text in asterisks (`*smiles* Hello there.`) is spoken exactly as written; nothing strips it before it reaches the synthesizer.

### Configuration

The resident backend's host, port, and binary are machine-local, read from the environment the same way the LLM backend's are (see [Environment variables](#environment-variables)) — a portable `.evoke` file names a speaker, never a host or a port.

The [`AUDIO`](../file-format/declarations.md#audio) settings travel with the character, so the same block means the same thing whether `evoke audio` or `/voice` reads it. Two are the exception: `cfg_scale` and `ddpm_steps` have no field in the server's request schema, so they reach the one-shot runtime and not this one. A reply spoken while either is set is reported rather than silently losing them.

## Flags

| Flag | Default | Description |
|:-----|:--------|:------------|
| `--stream` | `false` | Stream the reply token-by-token as it generates, instead of showing it once complete. Overrides the `CHAT` declaration's `stream` and the `chat.stream` setting for the session. |
| `--no-tui` | `false` | Use the plain line-based interface instead of the full-screen UI. |
| `--new` | `false` | Start a new conversation instead of resuming the [stored one](#conversation-memory) for these inputs. |
| `-v`, `--verbose` | `false` | Print the merged composition before compiling. |

## Environment variables

| Variable | Default | Description |
|:---------|:--------|:------------|
| `EVOKE_CHAT_HOST` | `127.0.0.1` | Loopback host the managed backend binds to. |
| `EVOKE_CHAT_PORT` | `8080` | Port the managed backend binds to. |
| `EVOKE_LLAMA_SERVER` | `llama-server` | The `llama-server` executable (name on `PATH` or absolute path). |
| `EVOKE_CHAT_MODEL_PATH` | — | Extra model directories to search (OS path-list separated). Combined with `chat.model_paths`. |
| `EVOKE_CHAT_STARTUP_TIMEOUT` | `180s` | How long to wait for the backend to become healthy before giving up. |
| `EVOKE_AUDIO_HOST` | `127.0.0.1` | Loopback host the resident [voice backend](#spoken-replies) binds to. |
| `EVOKE_AUDIO_PORT` | `8090` | Port the resident voice backend binds to. Distinct from the LLM backend's so both can run at once. |
| `EVOKE_AUDIO_SERVER_EXECUTABLE` | `mlx_audio.server` | The resident voice backend executable (name on `PATH` or absolute path). |
| `EVOKE_AUDIO_PLAYER` | `afplay` | The audio player `/voice` plays a synthesized reply through. |
| `EVOKE_AUDIO_STARTUP_TIMEOUT` | `180s` | How long to wait for the voice backend to become healthy before giving up. |

Settings in `~/.evoke/settings.json` (`chat.executable`, `chat.host`, `chat.port`) override these.

Two presentation settings control how replies are shown:

- `chat.color` (`on` / `off` / `auto`, default `auto`) — ANSI styling of speaker labels and reply emphasis. `auto` enables it only when writing to a terminal (and honors `NO_COLOR`). Set with `evoke settings set chat.color <on|off|auto>`.
- `chat.stream` (`on` / `off` / `auto`, default off) — stream the reply as it generates, versus rendering it once complete. A `stream` setting on the `CHAT` declaration overrides it, and the `--stream` flag overrides both. Set with `evoke settings set chat.stream <on|off|auto>`.

## Example session

```console
$ evoke chat chat

Starting llama.cpp backend (mistral-nemo) ...
Character: assistant
Backend:   llama.cpp (managed)
Model:     mistral-nemo
Context:   8192 tokens
Ctrl-C or Ctrl-D to quit · /reset · /context · /image · /voice

You> What's the capital of France?

assistant> The capital of France is Paris.

You> ^D
Session ended.
```

## Exit codes

| Code | Meaning |
|:----:|:--------|
| `0` | Session ended cleanly (interrupt or EOF). |
| `1` | Resolution, compilation, backend startup, or backend crash error. |
| `2` | Usage error (no inputs given). |
