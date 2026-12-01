# Declarations

Every declaration has a registered definition that fixes its **merge mode**, whether it supports the **`!` negative channel**, whether it supports the **`?` default**, and its canonical **render order**. The seventeen declarations below are the implemented set.

## The built-in declarations

| Declaration | Merge | `!` negative | `?` default | Argument | Order |
|:------------|:------|:------------:|:-----------:|:--------:|:-----:|
| `NAME`        | singular      | — | — | — | 10 |
| `CHARACTER`   | accumulating  | — | — | — | 20 |
| `PERSONALITY` | accumulating  | ✓ | ✓ | — | 30 |
| `BACKSTORY`   | accumulating  | — | — | — | 40 |
| `VOICE`       | accumulating  | ✓ | ✓ | — | 45 |
| `APPEARANCE`  | accumulating  | ✓ | ✓ | — | 50 |
| `APPAREL`     | accumulating  | ✓ | ✓ | — | 60 |
| `ENVIRONMENT` | accumulating  | ✓ | ✓ | — | 70 |
| `SCENARIO`    | singular      | — | ✓ | — | 80 |
| `PROMPT`      | accumulating  | ✓ | ✓ | — | 90 |
| `IMAGE`       | singular      | ✓ | ✓ | optional | 100 |
| `LORA`        | singular      | — | ✓ | required | 110 |
| `DETAILER`    | singular      | ✓ | ✓ | required | 120 |
| `CHAT`        | singular      | — | ✓ | — | 130 |
| `KNOWLEDGE`   | singular      | — | ✓ | required | 140 |
| `AUDIO`       | singular      | — | ✓ | — | 150 |
| `MESH`        | singular      | — | ✓ | — | 160 |

- **Merge** — how repeated contributions combine. See [Merge Modes](merge-modes.md). The structured declarations (`IMAGE`, `LORA`, `DETAILER`, `CHAT`, `KNOWLEDGE`, `AUDIO`, `MESH`) are singular **per argument** but resolve by [field-level layering](merge-modes.md#structured-field-level-overlay), not all-or-nothing: a block only needs to name the settings it changes and inherits the rest, and for a key two files both set, the later argument wins.
- **`!` negative** — whether values may be routed to the exclusion channel. See [Prefixes & Channels](prefixes.md).
- **`?` default** — whether values may be marked as defaults used only when nothing more specific exists.
- **Order** — the canonical, ascending order renderers use so output is deterministic rather than dependent on file order. This is not the order the image prompt is assembled in; see [the image command](../cli/image.md).

## Which command consumes which declaration

A declaration is only meaningful to the commands that read it. `image`, `chat`, `audio`, and `mesh` consume overlapping but distinct subsets, and a declaration ignored by a command costs nothing there — it is simply not rendered.

| Declaration | `evoke image` | `evoke chat` | `evoke audio` | `evoke mesh` |
|:------------|:--------------|:-------------|:--------------|:-------------|
| `NAME`        | output directory name (not part of the prompt) | the character's name | output file name | — |
| `CHARACTER`   | — | identity | — | — |
| `PERSONALITY` | — | personality, plus "traits to avoid" from the `!` channel | — | — |
| `BACKSTORY`   | — | backstory | — | — |
| `VOICE`       | — | — | the speaker description | — |
| `APPEARANCE`  | positive / negative prompt | — | — | — |
| `APPAREL`     | apparel conditioning | — | — | — |
| `ENVIRONMENT` | environment conditioning | — | — | — |
| `SCENARIO`    | — | the opening turn | — | — |
| `PROMPT`      | shot composition (positive / negative) | — | — | — |
| `IMAGE`       | sampler settings and prompt text | — | — | — |
| `LORA`        | LoRA chain | — | — | — |
| `DETAILER`    | per-region inpaint prompts | — | — | — |
| `CHAT`        | — | runtime, sampling, and system instructions | — | — |
| `KNOWLEDGE`   | — | retrieval sources | — | — |
| `AUDIO`       | — | — | runtime, model, and sampling settings | — |
| `MESH`        | — | — | — | reconstruction models and settings |

`CHARACTER`, `PERSONALITY`, `BACKSTORY`, and `SCENARIO` are **chat-only**. They describe identity, disposition, history, and narrative situation — none of which a diffusion model can render — so the image pipeline does not put them in the prompt. This means a character file can carry a full identity and backstory without it competing for the image prompt's limited attention. Everything drawable about a subject belongs in `APPEARANCE`.

`VOICE` and `AUDIO` are **audio-only**, and they split the same way `APPEARANCE` and `IMAGE` do: `VOICE` describes the speaker, `AUDIO` configures what renders that description. Neither reaches an image prompt or a chat system prompt.

`MESH` is read by `evoke mesh` and nothing else. Reconstruction is conditioned on the source image alone, so no content declaration reaches it either; what the mesh looks like is decided when the image is generated.

For guidance on writing the content of these blocks well, see the style guide at `skills/evoke-authoring/references/style-guide.md`.

## Reference

### NAME

The human-facing character or entity name. **Singular** — a single explicit value. No negative channel (a name has no meaningful "negative prompt"), no default.

```text
NAME
    Ashley
```

### CHARACTER

A stable factual description of who the character is. **Accumulating**; positive only — there is no negative channel, because an identity has no meaningful "not this" (contradictions belong in `!PERSONALITY`). **Chat-only** — not rendered into image prompts; drawable detail goes in `APPEARANCE`. `IDENTITY` is accepted as a migration alias for `CHARACTER`.

```text
CHARACTER
    Ashley is an emergency-room nurse and the most senior person on the night shift.
    She trains every new hire on the ward, which is why she is the one paged when a case goes wrong.
```

### PERSONALITY

Behavioral tendencies and traits. **Accumulating**; supports the negative channel and defaults. **Chat-only** — not rendered into image prompts.

```text
PERSONALITY
    explains each procedure while she performs it, so nobody has to ask what is happening
    goes brisk and formal the moment a case turns serious, and stays that way until it is over
    deflects direct flirting by handing the patient a task

!PERSONALITY
    cruel, emotionally detached
```

### BACKSTORY

Canonical background information. **Accumulating**, positive only. **Chat-only** — not rendered into image prompts, so it can be as long as the character needs.

```text
BACKSTORY
    Trained in Milwaukee, moved to Chicago for her first hospital job.
```

### VOICE

What the subject **sounds** like — timbre, pitch, pace, accent, and vocal texture. **Accumulating**, with `?` default support.

```text
VOICE
    low alto, slight rasp, unhurried cadence
```

[`evoke audio`](../cli/audio.md) renders it: the merged positive values join into one description and become the speaker instruction a description-conditioned synthesis model reads. It stays out of image prompts, the chat system prompt, and `knowledge.db`.

Two boundaries keep it coherent:

- **`VOICE` describes the voice, not the words.** How the character sounds is `VOICE`; what they say and how they phrase it is `PERSONALITY` and the `CHAT` instructions. "Rarely uses contractions" is a language trait a text model acts on — it belongs there, not here.
- **`VOICE` is content, not engine configuration.** The model, backend, and sampling settings live in [`AUDIO`](#audio), which is to `VOICE` what `IMAGE` is to `APPEARANCE`. `VOICE` does not grow `key = value` settings.

Write it as short comma-separated phrases, the way `APPEARANCE` is written — a synthesis model conditioned on a description reads phrases, and so does a language model, so phrases survive either consumer.

A description is not a stable identity. A synthesis model given the same description twice produces a recognisably different speaker each time, so a `VOICE` block casts a voice rather than fixing one. To pin a particular rendering, keep the clip you liked and name it with `AUDIO reference`.

### APPEARANCE

General visible physical traits. **Accumulating**; supports the negative channel and defaults.

```text
APPEARANCE
    (violet skin:1.25)
    small round body, glowing speckles, large luminous eyes

!APPEARANCE
    scary, slimy, monstrous
```

### APPAREL

Clothing and accessories. **Accumulating**; supports the negative channel and defaults. This is deliberately broad for the MVP — narrower declarations like `OUTFIT` or `FOOTWEAR` may come later.

```text
?APPAREL
    green shirt, blue jeans

APPAREL
    heavy green winter coat, black boots
```

The `?` default apparel is used only when no explicit `APPAREL` appears in the composition.

### ENVIRONMENT

Scene and setting details. **Accumulating**; supports the negative channel and defaults. In the MVP, `ENVIRONMENT` carries the entire scene/setting role — there is no separate `LOCATION` declaration.

```text
ENVIRONMENT
    pine forest, tall evergreen trees, soft morning mist
```

### SCENARIO

The current narrative or conversational situation. **Singular** (one active value); supports defaults, positive only. **Chat-only** — it seeds the opening turn and is not rendered into image prompts.

```text
SCENARIO
    Ashley is checking the user's temperature after they arrived with a fever.
```

### PROMPT

The shot composition — subject count, framing, and what the subject is doing. **Accumulating**; supports the negative channel and defaults.

A character file states its own composition as a default, so selecting the character alone still yields a coherent single-subject shot:

```text
?PROMPT
    1girl, solo
```

A shot file states one explicitly. Because override is whole-channel, that replaces the character's default entirely rather than adding to it:

```text
PROMPT
    1girl, 1boy, embracing, arms around waist, upper body
```

The negative channel carries what the composition has to suppress — `!PROMPT duplicate, clone, multiple views`. Written explicitly it applies to every composition, including ones where a shot file replaced the positive channel, because a declaration's positive and negative channels resolve independently.

### IMAGE

Pipeline stage configuration for image generation. **Singular** (per argument); supports the negative channel and defaults. The argument names the stage (e.g., `upscale`); an unnamed IMAGE is the base generation stage. Values are a mix of `key = value` settings and prompt text lines.

```text
IMAGE
    checkpoint = riMixIllustriousAnima_riMixV2.safetensors
    steps = 40
    cfg = 4
    width = 1216
    height = 832

IMAGE upscale
    upscale_model = 4x-UltraSharp.pth
    factor = 2
    steps = 12
    denoise = 0.3
```

**Settings:** `base`, `checkpoint`, `group`, `steps`, `cfg`, `sampler_name`, `scheduler`, `width`, `height`, `denoise`, `disabled`. Split-architecture bases load the diffusion model, text encoder, and VAE as three files instead of a checkpoint: `unet`, `clip`, `clip_type`, `vae`, `weight_dtype`, `shift`, and — where the base supports it — `nag_scale`, `nag_alpha`, `nag_tau`. For `IMAGE refine`: `steps`, `cfg`, `sampler_name`, `scheduler`, `denoise`, `disabled`. For `IMAGE upscale`: `upscale_model`, `factor`, `steps`, `cfg`, `sampler_name`, `scheduler`, `denoise`, `tile_width`, `tile_height`, `disabled`. For `IMAGE edit`: `steps`, `cfg`, `sampler_name`, `scheduler`, `denoise`, `disabled` — no `width` or `height`, since the source image dictates the size. For `IMAGE paint`: `unet`, `clip`, `clip_type`, `vae`, `weight_dtype`, `shift`, `cfg_norm`, `steps`, `cfg`, `sampler_name`, `scheduler`, `denoise`, `disabled`.

`base` on the unnamed stage names the model architecture to render — `sdxl` (the default), `anima`, `krea2`, `moss`, `zimage`, or `flux2`. It selects which node graph the composition compiles into and which defaults it inherits, and each architecture reads only its own model settings, so a `checkpoint` means nothing under `anima`. Set it in the pipeline file that supplies the model files. A `base` on `IMAGE refine`, `IMAGE upscale`, `IMAGE edit`, or `IMAGE paint` is ignored. `paint` renders one architecture and nothing selects it: an instruction-edit model has nothing to do with the one that generated the image, so the composition's `base` would be answering a different question.


`IMAGE refine` is a second sampler pass over the base pass's latent, before anything is decoded. Only an architecture whose template samples twice reads it — `krea2` does, and it is on by default there; the rest resolve the stage and ignore it. Like `IMAGE upscale` it is a complete sampler spec rather than an adjustment of the base stage's, because the base stage has to keep sampling from noise at `denoise = 1.0` for the same pipeline file to serve a single-pass architecture. Its `denoise` is how much of the first pass it re-samples.

```text
IMAGE refine
    steps = 3
    cfg = 1
    scheduler = beta57
    denoise = 0.6
```

`IMAGE edit` configures [`evoke edit`](../cli/edit.md) and is read by no other command. Like `IMAGE upscale` it is a complete sampler spec rather than an adjustment of the base stage's: the base stage samples from noise at `denoise = 1.0`, and an edit that inherited that would discard the source image. Its `denoise` is what decides how much of the source survives.

```text
IMAGE edit
    steps = 30
    cfg = 4
    denoise = 0.45
```

`IMAGE paint` configures [`evoke paint`](../cli/paint.md) and is read by no other command. It shares nothing with the unnamed stage or with `IMAGE edit` — an instruction-edit model has no relationship to the architecture that generated the image, so it names its own `unet`, `clip`, and `vae`, and its `?` defaults never collide with a generation pipeline's.

```text
IMAGE paint
    unet = qwen_image_edit_2509_fp8_e4m3fn.safetensors
    clip = qwen_2.5_vl_7b_fp8_scaled.safetensors
    steps = 20
    cfg = 4.0
```

`disabled = true` switches a stage off — see [Disabling a stage](#disabling-a-stage). `group` shelves the output directory — see [Grouping output](#grouping-output).

### LORA

LoRA model definition. **Singular** (per argument); supports defaults. The argument is the reference name. Values are `key = value` settings.

```text
LORA rimix
    model = rimix_v2.safetensors
    strength = 0.8
    clip = 0.8
```

**Settings:** `model` (required — the filename), `base`, `strength` (default 1.0), `clip` (default 1.0), `disabled`.

`base` declares the architecture the weights were trained against, and means exactly what it does on `IMAGE` — including its default. LoRA weights cannot load into a different base model, so a `LORA` whose `base` does not match the composition's is **skipped**, not an error: one file can carry a variant per architecture and stay composable with either pipeline. Omitting it selects `sdxl`, so an untagged `LORA` is an SDXL LoRA and is skipped under any other base. Set `base` only to name an architecture that is *not* the default.

### DETAILER

Inpainting detailer configuration. **Singular** (per argument); supports the negative channel and defaults. The argument names the body region: `face`, `eye`, `upper_body`, `lower_body`, `hand`. Values are a mix of `key = value` settings and prompt text lines.

```text
?DETAILER face
    clear visible irises, defined iris ring
    detector = bbox/face_yolov8m.pt
    guide_size = 1024
    max_size = 1536
    steps = 15
    cfg = 3
    denoise = 0.3
    max_detection = 2

!DETAILER face
    empty eyes, missing iris
```

**Settings:** `detector`, `guide_size`, `max_size`, `steps`, `cfg`, `sampler_name`, `scheduler`, `denoise`, `feather`, `bbox_threshold`, `bbox_dilation`, `bbox_crop_factor`, `noise_mask_feather`, `drop_size`, `max_detection`, `disabled`.

A later file can raise `max_detection` — or set `disabled = true` — with a `DETAILER face` block naming only that setting; the detector, sizes, and prompt text are inherited. See [field-level layering](merge-modes.md#structured-field-level-overlay).

### CHAT

Interactive-chat configuration consumed by [`evoke chat`](../cli/chat.md). **Singular** with field-level default overlay (like `IMAGE`/`LORA`): a general file may supply `?CHAT` defaults that a more specific file overrides field by field. Values are a mix of `key = value` settings and free-text lines; the free text becomes extra chat-specific system instructions. It does not affect image generation.

```text
?CHAT
    backend = llama.cpp
    model = MN-Violet-Lotus-12B.Q4_K_M.gguf
    context_window = 8192
    gpu_layers = 99
    temperature = 0.85
    max_output_tokens = 512
    Stay in character at all times.
```

**Settings:** `backend` (`llama.cpp` or `mlx`), `model`, `context_window`, `gpu_layers`, `max_output_tokens`, `safety_margin`, `min_recent_turns`, `temperature`, `top_p`, `repeat_penalty`, `seed`, `stop`, `thinking`, `stream`, `prompt_cache`.

`model` names a model — like a `checkpoint` in `IMAGE` — resolved against the model directories in trusted local settings, so a `.evoke` file names the model, not a machine path, and stays portable. For `llama.cpp` it is a GGUF file name; for `mlx` it is a model directory or a Hugging Face repo id. Evoke launches and manages the backend process for the session. `thinking = off` disables a reasoning model's chain of thought per request, which matters because a reasoning model can spend the whole `max_output_tokens` budget thinking and return no answer. `gpu_layers` has no effect on `mlx`, which reports it as ignored. `stream = on` shows each reply as it generates rather than once complete. `prompt_cache` caps the memory the backend spends remembering recent prompts (`8GB`, `512MB`); `mlx` sets no cap of its own, so a long session on a large model can otherwise grow it past what the machine has. See [`evoke chat`](../cli/chat.md) for how a model resolves and how the backend is acquired.

### KNOWLEDGE

A retrieval source for retrieval-augmented generation during chat. **Singular per argument** (the argument names the source); supports defaults, positive only. **Chat-only.**

```text
KNOWLEDGE lore
    db = lore.db
    top_k = 5
    embed_model = nomic-embed-text
```

**Settings:** `db` (required), `top_k`, `embed_model`.

`db` is a SQLite file **name**, resolved against the same `chat.model_paths` directories as the `CHAT` `model` setting, so the file stays portable. The database holds pre-embedded text chunks; at each turn the user's message is embedded via an ollama-compatible endpoint and the closest `top_k` chunks are injected as reference material.

Build the database from a directory of markdown and `.evoke` files with [`evoke knowledge`](../cli/knowledge.md). `embed_model` is optional and normally omitted: the database records the model it was built with, and chat adopts it. Set it only to override that — a conflict between the two is an error rather than a silent drop in retrieval quality.

### AUDIO

Runtime configuration for speech synthesis — the model that renders a `VOICE` and how it samples. **Singular**, structured, with `?` default support and no argument.

```text
AUDIO
    model = mlx-community/VoxCPM2-bf16
    reference = sumi.wav
    speed = 0.95
```

| Setting | Meaning |
|:--------|:--------|
| `model` | the synthesis model: a repo id, or a directory name resolved against `chat.model_paths` |
| `reference` | a clip to clone, resolved against the working directory then `chat.model_paths` |
| `ref_text` | the transcript of `reference`; omitting it makes the runtime transcribe the clip itself |
| `voice` | a named preset, for models that ship them |
| `format` | output container (`wav` by default; anything else needs `ffmpeg`) |
| `speed`, `cfg_scale`, `ddpm_steps`, `temperature`, `top_p`, `top_k`, `lang_code`, `max_tokens` | sampling and decoding controls passed to the runtime |

Settings are a whitelist rather than a passthrough. A name not listed above is reported and ignored, because settings arrive from file content and forwarding an arbitrary one would let a file choose the runtime's arguments.

`cfg_scale` and `ddpm_steps` reach [`evoke audio`](../cli/audio.md) only. The resident server behind [`evoke chat`'s `/voice`](../cli/chat.md#spoken-replies) has no field for either, and reports them rather than dropping them in silence.

`reference` and `VOICE` are not alternatives. `VOICE` is always the description of the speaker; `reference` pins which rendering of that description you got, the way a seed pins a roll. When both are present the clip decides the identity.

Like every structured declaration, settings layer per key: a file that sets only `speed` keeps the `model` another file named.

### MESH

Configuration for image-to-3D reconstruction with [`evoke mesh`](../cli/mesh.md). **Singular**, structured, with `?` default support, no argument, and settings only: the model sees the source image and no text, so a free-text line has nowhere to go.

```text
MESH
    resolution = 512
```

| Setting | Default | Meaning |
|:--------|:--------|:--------|
| `model` | `trellis_2_int8_convrot.safetensors` | the reconstruction model, in `models/diffusion_models` |
| `weight_dtype` | `default` | the model's load precision |
| `clip_vision` | `dino_v3_L_naf_fp32.safetensors` | the image encoder that conditions the model |
| `shape_vae`, `texture_vae` | `trellis_2_shape_vae_bf16.safetensors`, `trellis_2_texture_vae_bf16.safetensors` | the decoders for geometry and colour |
| `background_removal` | `birefnet.safetensors` | the model that cuts the subject out of the source |
| `structure_steps`, `shape_steps`, `refine_steps`, `texture_steps` | `12`, `20`, `12`, `12` | steps for each of the four sampling passes |
| `cfg`, `texture_cfg` | `7.5`, `1.0` | guidance for the geometry passes and the texture pass |
| `resolution` | `1024` | voxel resolution the shape is refined to; bounds surface detail and decides the mesh's size |
| `remesh` | `768` | voxel resolution of the watertight rebuild that the normal and occlusion maps bake from (`baked` only) |
| `faces` | `0` | polygon budget of the final mesh; `0` keeps every face the decoder produced. Decimation needs CUDA: it fails on Apple Silicon (MPS) |
| `texture` | `vertex` | `vertex` paints colour onto the mesh's vertices; `baked` unwraps UVs and bakes PBR texture maps |
| `texture_size` | `4096` | size of the baked colour, metallic, and roughness maps (`baked` only) |
| `unwrap` | `adaptive` | UV segmenter for `baked`: `pec` runs on the GPU and needs CUDA; `adaptive` runs on the CPU |

`texture = baked` is the PBR path, and it needs a GPU the `pec` segmenter supports. On Apple Silicon `pec` fails outright, and `adaptive` takes hours on a full-density mesh and splits it into roughly one UV chart per two faces, so vertex colour is the default.

A name not listed above is ignored. Like every structured declaration, settings layer per key, so a file that sets only `resolution` keeps everything else.

`MESH` belongs in its own file, the way `IMAGE` belongs in a pipeline file. Nothing about a character decides how its render is rebuilt as geometry.

## Disabling a stage

`IMAGE`, `LORA`, and `DETAILER` accept a `disabled` setting, so a composition can switch off a pass that another file supplied. A `no-upscale.evoke` holding just this is enough for a quick draft pass:

```text
IMAGE upscale
    disabled = true
```

```bash
evoke image character pipeline no-upscale
```

- **Exactly `true` disables.** `TRUE`, `1`, and `yes` are not recognized and leave the stage on. There is no validation warning for a misspelled value.
- **It layers like any other setting**, so a later argument can set `disabled = false` to turn a stage back on, and the last file to name the key wins. See [field-level layering](merge-modes.md#structured-field-level-overlay).
- **`evoke inspect` renders a disabled block with a leading `!`** — `!DETAILER face` — which is the quickest way to confirm what a composition actually turned off.

What each one disables:

| Declaration            | Effect                                                                    |
| :--------------------- | :------------------------------------------------------------------------ |
| `IMAGE refine`         | the second sampler pass is skipped, on a base that runs one               |
| `IMAGE upscale`        | the upscale pass is skipped                                               |
| `IMAGE edit`           | `evoke edit` falls back to the architecture's built-in edit defaults      |
| `IMAGE paint`          | `evoke paint` falls back to its architecture's built-in defaults          |
| `DETAILER <region>`    | that region's inpaint pass is skipped                                     |
| `LORA <name>`          | dropped from the LoRA chain; references to it resolve to nothing          |
| `IMAGE` (unnamed base) | **not** a way to skip generation — only makes the base stage's settings and prompt text be ignored, falling back to built-in defaults. Rarely what you want. |

`CHAT` and `KNOWLEDGE` do not support `disabled`; `evoke chat` reports it as an ignored unknown setting.

### The other two ways a stage ends up off

Both come up when hunting down a detailer that never ran:

- **An explicit negative block with no positive contribution anywhere** disables the stage. `!DETAILER hand` on its own means "there is no hand detailer, and here is the negative prompt for it" — nothing positive ever configured it. A `?DETAILER hand` default *plus* an explicit `!DETAILER hand` means "use the default config with this negative prompt," not "disable."
- **The generator disables anything it cannot configure**: a detailer whose resolved settings include no `detector`, or an upscale stage with no `upscale_model`. Settings alone never switch a stage *on* — some file in the composition has to supply the detector or model, so a shot file that sets only `max_detection` for a region no file has configured changes nothing.

## Grouping output

Generated images land in a directory named after the composition's `NAME`. The base `IMAGE` stage's `group` setting nests that directory under a shared one, so a set of characters can be shelved together without losing their individual directories:

```text
IMAGE
    group = noir-test
```

A character whose `NAME` is `Sumi` then writes to `noir-test/sumi/` instead of `sumi/`. Because `group` layers like any other setting, a `noir-test.evoke` holding only the two lines above is enough — add it to the command and every character in the run is shelved together, leave it out and the path is back to normal:

```bash
evoke image sumi portrait noir-test
```

- **The group nests, it does not replace.** The `NAME` directory is still there underneath, so `evoke view` still shows which character a render belongs to.
- **A group may nest further.** `group = tests/noir` writes to `tests/noir/<name>/`.
- **It is normalized like `NAME`** — lowercased, non-alphanumeric runs collapsed to underscores, per path segment. Leading slashes and `..` normalize away rather than escaping the output root.
- **Only the base stage's `group` is read.** Setting it on `IMAGE upscale` does nothing, and a disabled base stage drops it along with the rest of its settings.

## What isn't here

The fifteen declarations above are the complete set. Using any other name is an *unknown declaration* validation error. Namespaced/dotted extension names (`FOO.BAR`) are also rejected.
