# evoke mesh

Reconstruct an existing image as a coloured 3D model, saved as a GLB, the format Civitai's 3D section and most 3D viewers accept. By default the colour is painted onto the mesh's vertices. `texture = baked` produces PBR texture maps instead (base colour, metallic, roughness, normal, and ambient occlusion), which needs a CUDA GPU in practice. See [`MESH`](../file-format/declarations.md#mesh).

```console
$ evoke mesh -i <image> [input]...
```

```console
$ evoke mesh -i ~/output/images/sumi/ill_sumi_01.png
```

## There is no text-to-3D

The model behind this command, TRELLIS.2, is conditioned on an **image**, through a vision encoder. No prompt reaches it. Text-to-3D is two steps: generate the image with [`evoke image`](image.md), then reconstruct it here. The first step is where the composition matters.

A model can only rebuild what the image shows, so the image that makes a good mesh is a particular kind of shot. A shot file is the place for it:

```text
PROMPT
    solo, full body, standing, straight-on, facing viewer, spread arms

!PROMPT
    cropped, out of frame, from side, from behind

ENVIRONMENT
    simple background, white background
```

- **The whole subject in frame.** A cropped foot is a missing foot.
- **Facing the camera, arms away from the body.** Anything hidden is invented on the far side, and limbs pressed to the torso fuse with it.
- **A plain background.** The background is removed before reconstruction, and a busy one removes badly.
- **One subject.** Two characters reconstruct as one object.

That file's explicit `PROMPT` replaces the character's `?PROMPT`, so it restates the subject count with `solo`. Its explicit `ENVIRONMENT` suppresses a character's `?ENVIRONMENT` default, but `ENVIRONMENT` accumulates, so a character file with an explicit one still adds its scene.

## Inputs are optional

The command reads **only `MESH`** from its inputs. With no inputs it runs on the built-in defaults, which is the normal case:

```console
$ evoke mesh -i shot.png
$ evoke mesh -i shot.png draft-mesh
```

Where `draft-mesh.evoke` lowers the cost of a run:

```text
MESH
    resolution = 512
```

Inputs resolve exactly as in [`evoke image`](image.md), so a selector, a path, or a registry reference all work. See [`MESH`](../file-format/declarations.md#mesh) for every setting.

## Where the mesh is saved

Each mesh is named after its source image, under a `meshes` directory beside ComfyUI's `images` directory. An image under the [`output_path`](settings.md) keeps its directory:

| Source | Mesh |
|:-------|:-----|
| `<output>/images/sumi/ill_sumi_01.png` | `<output>/meshes/sumi/ill_sumi_01_00001_.glb` |
| `~/Downloads/ref.png` | `<output>/meshes/ref_00001_.glb` |

ComfyUI adds the counter. The GLB carries the submitted workflow and the `evoke` metadata block in its `asset.extras`, as a PNG carries them in its text chunks.

## From the viewer

[`evoke view`](index.md) binds `m` to this command. It runs at once on the displayed image, with no input line: a mesh is reconstructed from the image alone, so there is nothing to type. To use a `MESH` file, run the command from a shell.

## Required models

None of these ship with ComfyUI. All are on Hugging Face under `Comfy-Org`:

| File | Directory |
|:-----|:----------|
| `trellis_2_int8_convrot.safetensors` | `models/diffusion_models` |
| `trellis_2_shape_vae_bf16.safetensors` | `models/vae` |
| `trellis_2_texture_vae_bf16.safetensors` | `models/vae` |
| `dino_v3_L_naf_fp32.safetensors` | `models/clip_vision` |
| `birefnet.safetensors` | `models/background_removal` |

The TRELLIS.2 nodes are part of core ComfyUI, so no custom node pack is needed.

## Apple Silicon

On MPS, `torch.sort` returns integer values rounded through float32 once they exceed 2²⁴, although the order it returns is exact. TRELLIS.2's voxel hashmap (`TorchHashMap` in `comfy/ldm/trellis2/flexgemm.py`) sorts keys far larger than that and searches the rounded values, so most neighbour lookups miss. The result is a mesh of disconnected horizontal slivers, or `RemeshMesh` failing with an index out of bounds. Until ComfyUI stops relying on those values, the hashmap needs its keys indexed by the returned order:

```python
keys = keys.to(torch.long)
order = torch.argsort(keys)
self.sorted_keys = keys[order]
```

Two defaults also exist for this platform, because the nodes behind them fail on MPS regardless of the fix above: `texture = vertex`, since the UV unwrap the `baked` path needs does not run, and `faces = 0`, since decimation needs an int64 `scatter_reduce` that MPS does not implement.

## What it costs

A run is four diffusion passes followed by mesh processing, so it takes minutes rather than seconds. `resolution` decides both surface detail and size: at `1024` a full-body character decodes to several million faces and a GLB of a couple of hundred megabytes. `faces` decimates that to a budget, but only where decimation runs, which excludes Apple Silicon; there, lowering `resolution` is the way to a lighter mesh.

Measured on Apple Silicon (M5 Max) at the default `1024`: the four passes take about two and a half minutes together and the mesh is ready seconds later. At `1536` the refine pass alone runs at about 40 seconds a step, roughly ten times slower.

## Flags

| Flag | Default | Description |
|:-----|:--------|:------------|
| `-i`, `--input` | — | **Required.** Path to the source image. |
| `-v`, `--verbose` | `false` | Print the merged composition and the ComfyUI request payload. |

## Environment variables

| Variable | Default | Description |
|:---------|:--------|:------------|
| `COMFY_URL` | `http://127.0.0.1:8188` | ComfyUI server URL |
| `EVOKE_OUTPUT_DIR` | — | Overrides `output_path` when naming the mesh after its source. |

## Exit codes

| Code | Meaning |
|:----:|:--------|
| `0` | Workflow submitted successfully. |
| `1` | Upload, resolution, parse, validation, or generation error. |
| `2` | Usage error (no `-i`). |
