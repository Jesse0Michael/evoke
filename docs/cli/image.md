# evoke image

Compose `.evoke` files by selector, local path, or registry reference, merge them, and submit the result to a generation pipeline (currently ComfyUI).

```console
$ evoke image <input>...
```

## Input types

Each positional argument is classified as one of six input types:

| Type | Pattern | Example |
|:-----|:--------|:--------|
| **Selector** | Tag expression | `character`, `nurse+modern` |
| **Local path** | Starts with `./`, `../`, is absolute, or ends in `.evoke` | `./sumi.evoke` |
| **Registry reference** | Starts with `@` | `@jesse/sumi` |
| **Literal prompt** | Contains spaces | `"a scientist in a lab"` |
| **Batch count** | `x` or `X` followed by a positive integer | `x25` |
| **Enumeration marker** | `xall`, case-insensitive | `xall` |

### Selectors

A selector matches files from the local index by tag. Tags are declared in the `TAGS` block of each `.evoke` file, and the index adds each file's base name as an implicit tag — `sumi.evoke` is reachable as `sumi` whether or not it declares any tags of its own.

When several files match a single-tag selector and one of them is *named* for that tag, it wins outright. If `sumi.evoke`, `sumi-winter.evoke`, and `sumi-beach.evoke` all carry the tag `sumi`, then `evoke image sumi` always resolves `sumi.evoke`; the other two are reachable by their own names or by a tag they share that isn't a file name. Otherwise one of the matches is chosen at random, biased toward files that share tags with whatever the earlier selectors resolved. Base-name ranking applies to single-tag selectors only — no file is named `nurse+modern`, so matching one tag of several would let a single-facet file beat one that carries them all.

Simple tag selectors:
```console
$ evoke image character winter
```

Multiple tags joined with `+` require all tags to be present:
```console
$ evoke image nurse+modern forest
```

### Local paths

Direct file references bypass the index:
```console
$ evoke image ./sumi.evoke ./winter-coat.evoke
```

### Registry references

Pull files from the hosted registry:
```console
$ evoke image @jesse/sumi @jesse/winter-coat
```

Registry references are cached locally in `~/.evoke/library/` and tracked in a manifest file.

### Literal prompts

Any argument containing spaces is treated as a literal prompt string and added directly to the PROMPT declaration in the composition. Use shell quoting to pass multi-word strings:

```console
$ evoke image sumi.evoke "a female scientist in a science lab"
```

This merges the `sumi.evoke` file with the literal text appended to the positive prompt. Literal prompts compose with file-based PROMPT declarations — they accumulate just like any other PROMPT contribution.

A literal prompt is an **explicit** contribution, so it suppresses any `?PROMPT` default in the composition — passing a literal string replaces a character file's default shot composition rather than adding to it. It suppresses the other defaults too: `?PERSONALITY`, `?VOICE`, `?APPEARANCE`, `?APPAREL`, `?ENVIRONMENT`, and `?SCENARIO` all drop out, because a literal states its own subject and scene and an inherited default would contradict it rather than fill a gap. Explicit values in those declarations still apply, as do the structured declarations (`IMAGE`, `LORA`, `DETAILER`) and every `!` channel — a literal says nothing about the sampler, the LoRA stack, or what to avoid.

## What ends up in the prompt

Only the declarations a diffusion model can render are sent. The merged composition becomes two prompt strings, assembled in this order:

```text
positive:  IMAGE text → PROMPT → APPEARANCE → APPAREL → ENVIRONMENT
negative:  !IMAGE text → !PROMPT → !APPEARANCE → !APPAREL → !ENVIRONMENT
```

`CHARACTER`, `PERSONALITY`, `BACKSTORY`, and `SCENARIO` are **not** included — they carry identity, disposition, history, and narrative situation, which a diffusion model cannot render. They are consumed by [`evoke chat`](chat.md) instead. `VOICE` is not included either, and no command reads it yet — it describes how a subject sounds. `NAME` is used for the output directory, not the prompt — see [Grouping output](../file-format/declarations.md#grouping-output) to shelve several characters under a shared directory. Everything drawable about a subject belongs in `APPEARANCE`.

Order is significant. CLIP processes roughly 75 tokens per chunk and dilutes what comes later, so material near the front of the positive prompt carries more weight than material near the end. `IMAGE` text leads, which makes it the right place for quality tags and the wrong place for character detail.

Use `-v` to print the merged composition and the exact payload submitted.

## Selector resolution

Before selectors can be used, source paths must be configured:

```console
$ evoke settings set path ~/my-evoke-files
```

The file index is refreshed automatically before selector resolution. It is a SQLite database at `~/.evoke/index.db` that stores tags and declarations for fast selector matching.

## Flags

| Flag | Default | Description |
|:-----|:--------|:------------|
| `-b` | `1` | Number of images to generate. Each iteration re-resolves selectors independently, so when multiple files match a tag, each generation randomly picks one for variety. Overridden by an `xN` argument. With `xall` it becomes a per-combination multiplier. |
| `--out` | | Wait for each generation to finish and download its image into this directory, printing a `saved: <path>` line per file. Without it the command returns as soon as ComfyUI accepts the job. ComfyUI only. |
| `-v`, `--verbose` | `false` | Print the merged composition and ComfyUI request payload. |

## Bases

A **base** is the model architecture a composition targets. Each one is a ComfyUI node graph embedded in the binary, and the composition selects it with the `base` setting on its unnamed [`IMAGE`](../file-format/declarations.md#image) declaration:

```text
IMAGE
    base = anima
    unet = anima-base-v1.0.safetensors
```

| Base | Architecture | Notes |
|:-----|:-------------|:------|
| `sdxl` | SDXL / Illustrious, one checkpoint via `CheckpointLoaderSimple` | The default when no `base` is set. Reads `checkpoint`. `euler_ancestral`/`karras`, cfg 4, 40 steps, 1216x832. |
| `anima` | [Anima](https://huggingface.co/circlestone-labs/Anima), a Qwen-Image derivative loaded as three files | Comfy-Org's `image_anima_base_v1` reference graph. Reads `unet`, `clip`, `clip_type`, `vae`, `weight_dtype`, and `shift` instead of `checkpoint`. `euler`/`simple`, cfg 4, 30 steps. |
| `moss` | [MOSS-Image](https://huggingface.co/OpenMOSS-Team/MOSS-Image-SFT), a 5B DiT with a Qwen3.5 text encoder and the FLUX.2 VAE, loaded as three files | Comfy-Org's `image_moss_image_t2i` reference graph, minus the prompt enhancer. Reads `unet`, `clip`, `clip_type`, `vae`, `weight_dtype`, and `shift`. `er_sde`/`simple`, cfg 2.5, 25 steps (SFT); the undistilled Base wants 50 steps, cfg 3, `euler`. Width and height must be multiples of 16. |
| `zimage` | [Z-Image](https://huggingface.co/Tongyi-MAI/Z-Image-Turbo), a 6B DiT with a Qwen3-4B text encoder and the FLUX.1 VAE, loaded as three files | Comfy-Org's `image_z_image_turbo` reference graph. Reads `unet`, `clip`, `clip_type`, `vae`, `weight_dtype`, and `shift`. `res_multistep`/`simple`, cfg 1, 8 steps (Turbo); the undistilled Z-Image base wants ~30 steps and cfg 4. Width and height must be multiples of 16. |
| `flux2` | [FLUX.2 Klein](https://huggingface.co/black-forest-labs/FLUX.2-klein-4B), a 4B or 9B DiT with a Qwen3 text encoder and the FLUX.2 VAE, loaded as three files | Comfy-Org's `image_flux2_klein_text_to_image` reference graph. Reads `unet`, `clip`, `clip_type`, `vae`, `weight_dtype`, and `nag_scale`. `euler`/`flux2`, cfg 1, 4 steps (distilled); the undistilled base models want ~20 steps and cfg 5. Width and height must be multiples of 16. |

There is no flag for this. The pipeline file that supplies the checkpoint or the unet is what makes a composition SDXL or Anima, so switching architecture means composing a different pipeline file — and a flag could only ever contradict what that file already says:

```console
$ evoke image sumi anima
```

Each base carries its own defaults for anything the composition leaves unset. **Bases read different model settings and ignore each other's**: a `checkpoint` means nothing to `anima`, and `unet` means nothing to `sdxl`. Keep the settings for an architecture in the pipeline file that names it, as [`examples/anima.evoke`](https://github.com/jesse0michael/evoke/blob/main/examples/anima.evoke) does.

A base no template implements is an error that lists what is available:

```console
$ evoke image sumi flux-pipeline
evoke image: unknown IMAGE base "flux" (available: anima, flux2, krea2, moss, sdxl, zimage)
```

Base names are matched without regard to case or surrounding whitespace.

The LoRA chain, the upscale pass, the detailers, and the `Image Saver` metadata node behave identically under both.

### LoRAs and bases

LoRA weights are trained against one base model and cannot load into another. A [`LORA`](../file-format/declarations.md#lora) may declare the base it was built for, and one whose base does not match the active one is **skipped** rather than treated as an error:

```text
LORA sumi-illustrious
    model = sumi_illustrious_v3.safetensors
    strength = 0.8

LORA sumi-anima
    base = anima
    model = sumi_anima_v1.safetensors
    strength = 0.7
```

That lets one file carry a variant per architecture and stay composable with either pipeline. `base` defaults the same way here as on `IMAGE`, so the untagged block above is the SDXL variant and is skipped under `anima` — write `base` only for an architecture that is not the default. Skipped LoRAs are reported alongside the ComfyUI response.

### Shift

Anima's model config already samples at **shift 3.0**, so the `shift` setting is an *override*, not an enable. The `anima` base leaves it unset and takes the built-in value.

### Negative guidance at low CFG

`anima` and `flux2` can insert a `NAGuidance` node between the model chain and the sampler. It is off until `nag_scale` is set, so the default graph matches the reference exactly:

```text
IMAGE
    base = anima
    unet = anima-turbo-v1.0.safetensors
    cfg = 1
    steps = 10
    nag_scale = 5.0
```

This matters only on the turbo path. At cfg 1 there is no classifier-free guidance, so the negative prompt is inert — NAG restores it through cross-attention. Above cfg ~2 it is redundant. `nag_alpha` and `nag_tau` default to 0.5 and 1.5.

`anima` requires three model files that are not part of a stock ComfyUI install — `anima-base-v1.0.safetensors` in `models/diffusion_models`, `qwen_3_06b_base.safetensors` in `models/text_encoders`, and `qwen_image_vae.safetensors` in `models/vae`.

`moss` requires `moss_image_sft_int8_convrot.safetensors` (or the Base equivalent) in `models/diffusion_models`, `qwen3.5_9b_int8_convrot.safetensors` in `models/text_encoders`, and `flux2-vae.safetensors` in `models/vae`, on ComfyUI 0.42.0 or later. The text encoder loads through `CLIPLoader` type `moss_image`. See [`examples/moss.evoke`](https://github.com/jesse0michael/evoke/blob/main/examples/moss.evoke).

`zimage` requires `z_image_turbo_bf16.safetensors` (or a finetune of it) in `models/diffusion_models`, `qwen_3_4b.safetensors` in `models/text_encoders`, and `ae.safetensors` in `models/vae`. Its model config already samples at shift 3.0, so `shift` is an override here exactly as it is on `anima`. It has no `nag_scale`: Z-Image's transformer exposes no hook for `NAGuidance`, so at cfg 1 its negative prompt is inert. See [`examples/zimage.evoke`](https://github.com/jesse0michael/evoke/blob/main/examples/zimage.evoke).

`flux2` requires `flux-2-klein-4b.safetensors` in `models/diffusion_models`, `qwen_3_4b.safetensors` in `models/text_encoders`, and `flux2-vae.safetensors` in `models/vae`. Klein 9B pairs with `qwen_3_8b_fp8mixed.safetensors` instead. Keep `clip_type = flux2`: Klein 4B and Z-Image share the same Qwen3-4B encoder file, and ComfyUI builds Z-Image's encoder from it under any other type. Its `scheduler` defaults to `flux2`, a schedule computed from the step count and the image size that no stock scheduler reproduces; naming a stock scheduler (`simple`, `beta`) samples on that one instead. `flux2` is not a valid scheduler for `IMAGE upscale` or a `DETAILER`, which sample through stock samplers. See [`examples/flux2.evoke`](https://github.com/jesse0michael/evoke/blob/main/examples/flux2.evoke).

## Batch mode

Multiple generations from the same set of inputs, written either as the `-b` flag or as an `xN` argument in the input list. These two are equivalent:

```console
$ evoke image -b 5 anime character formal
$ evoke image anime character formal x5
```

Each of the 5 generations independently resolves selector inputs. When a selector matches multiple files, a different random pick is made each time — so you get variety across the batch rather than 5 identical images.

Static inputs (local paths, registry references, and literal prompts) are resolved once and shared across all iterations.

### The `xN` shorthand

`xN` may appear anywhere among the inputs — it is removed from the list before composing, so `x5 character` and `character x5` behave identically. The `x` is case-insensitive, and the count is **capped at 100**; a larger number is clamped to 100 rather than rejected.

When both forms are given, `xN` wins over `-b`. When several `xN` arguments are given, the last one wins.

`N` must be a positive integer. Anything else after the `x` — `x0`, `x-1`, `xfoo` — is not a batch count and falls through to selector classification, where it is looked up as an ordinary tag. A tag literally named `x5` is therefore unreachable as a bare argument; reference that file by path instead.

## Enumerating every combination

Batch mode *samples* the selectors — each generation makes a fresh random pick. The `xall` argument *enumerates* them instead, generating one image for every combination of matching files:

```console
$ evoke image ill character pose xall
```

If `character` matches 4 files and `pose` matches 3, that is 12 generations covering every pairing. A selector matching a single file contributes one option, so pinning part of the composition costs nothing — `ill` above resolves to one pipeline file and simply appears in all 12.

The order is deterministic: files are sorted by path within each selector, and the leftmost selector varies slowest. The same command over an unchanged corpus produces the same sequence every time.

Selectors are enumerated independently, so a file matching two of them can fill both slots in the same combination.

### `xall` with a batch count

`xall` and `xN` are separate axes and may be combined, in which case `xN` becomes a per-combination multiplier:

```console
$ evoke image ill character pose xall x3
```

That is 3 images of each of the 12 combinations — 36 total.

### The combination limit

The number of combinations is **capped at 100**. Unlike `xN`, which clamps a larger count, exceeding the limit is an error:

```console
$ evoke image character apparel xall
evoke image: xall would generate 480 combinations (character 12 x apparel 40), more than the limit of 100; narrow the selection or drop xall
```

Silently generating a subset would contradict the request, so the per-selector match counts are reported instead — add tags to narrow a slot, or pin one by path.

`xall` is case-insensitive and may appear anywhere among the inputs. It is not a selector: a tag literally named `xall` is unreachable as a bare argument, same as `x5`; reference that file by path instead.

## Environment variables

| Variable | Default | Description |
|:---------|:--------|:------------|
| `COMFY_URL` | `http://127.0.0.1:8188` | ComfyUI server URL |

## Output

The command prints which files were selected for each input, then submits the merged composition to ComfyUI:

```console
$ evoke image character winter
character
  selected: /path/to/sumi.evoke (selector)
winter
  selected: /path/to/winter-coat.evoke (selector)

prompt queued: <prompt-id>
```

## Exit codes

| Code | Meaning |
|:----:|:--------|
| `0` | Composition submitted successfully. |
| `1` | Resolution, parse, validation, or generation error. |
| `2` | Usage error (no inputs given). |
