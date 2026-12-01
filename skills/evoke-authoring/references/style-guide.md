# Style Guide

Rules for writing the _content_ of `.evoke` files. Format mechanics live in [File Format](file-format.md); this covers what to put in the blocks.

**Start here.** Which rules apply depends only on which declaration you are writing:

| Writing…                                                                      | Read                                              |
| :---------------------------------------------------------------------------- | :------------------------------------------------ |
| `APPEARANCE`, `APPAREL`, `ENVIRONMENT`, `PROMPT`, `IMAGE`, `LORA`, `DETAILER` | §2 and §3 — §3.12 first for `ENVIRONMENT`         |
| `CHARACTER`, `PERSONALITY`, `BACKSTORY`, `SCENARIO`, `CHAT` instructions      | §2 and §4                                         |
| `VOICE`, `AUDIO`                                                              | §2 and §1's `VOICE` note                          |
| `MESH`                                                                        | §1's `MESH` note — settings only, no content       |

§3 and §4 give opposite advice on purpose. Applying §3's rules to a chat block, or §4's to an image block, produces confidently wrong output both times.

---

## 1. Targets

A declaration is written for the **output targets** that consume it. Rules are grouped by target _class_, so a new target (audio, video) joins a class and inherits its rules.

| Class              | Today                    | Behavior                                                                                         |
| :----------------- | :----------------------- | :----------------------------------------------------------------------------------------------- |
| **Rendering** (§3) | `evoke image` → SDXL     | Doesn't reason. Renders every content word. Ignores negation and abstraction. Hard token budget. |
| **Language** (§4)  | `evoke chat` → llama.cpp | Reasons. Understands negation, abstraction, nuance. Wants prose.                                 |

§3 and §4 contradict each other by design. Neither is a universal rule about prompts.

### Who reads what

Ground truth from `internal/generate/comfyui/comfyui.go`, `internal/chat/prompt.go`, and `internal/audio/plan.go`. Keep accurate if those change. A dash costs nothing — that's what makes new targets cheap.

| Declaration                    | `image` (rendering)                         | `chat` (language)                       | `audio` (speech)    | `mesh` (3D)  |
| :----------------------------- | :------------------------------------------ | :-------------------------------------- | :------------------ | :----------- |
| `NAME`                         | output dir only — **never in the prompt**   | `"You are {name}."`                     | output file name    | —            |
| `CHARACTER`                    | —                                           | identity                                | —                   | —            |
| `PERSONALITY` / `!PERSONALITY` | —                                           | `"Personality:"` / `"Traits to avoid:"` | —                   | —            |
| `BACKSTORY`                    | —                                           | `"Backstory:"`                          | —                   | —            |
| `SCENARIO`                     | —                                           | opening turn                            | —                   | —            |
| `VOICE`                        | —                                           | —                                       | speaker description | —            |
| `APPEARANCE` / `!`             | positive / negative                         | —                                       | —                   | —            |
| `APPAREL` / `!`                | apparel conditioning                        | —                                       | —                   | —            |
| `ENVIRONMENT` / `!`            | environment conditioning                    | —                                       | —                   | —            |
| `PROMPT` / `!`                 | shot composition (positive / negative)      | —                                       | —                   | —            |
| `IMAGE` / `!`                  | sampler settings + text at prompt **front** | —                                       | —                   | —            |
| `LORA`                         | LoRA chain                                  | —                                       | —                   | —            |
| `DETAILER` / `!`               | per-region inpaint prompts                  | —                                       | —                   | —            |
| `CHAT`                         | —                                           | runtime, sampling, system instructions  | —                   | —            |
| `KNOWLEDGE`                    | —                                           | retrieval                               | —                   | —            |
| `AUDIO`                        | —                                           | —                                       | model and sampling  | —            |
| `MESH`                         | —                                           | —                                       | —                   | reconstruction |

- **No declaration is read by more than one target.** Every block is written for exactly one class, so it never has to satisfy two sets of contradictory rules. Expect that to change eventually — a voice target would likely read `PERSONALITY` — and a declaration that gains a second reader must then satisfy the strictest class that reads it.
- `CHARACTER`/`PERSONALITY`/`BACKSTORY`/`SCENARIO` cost the image prompt nothing. Write them as long as the character needs.
- Chat can't see `APPEARANCE`/`APPAREL`/`ENVIRONMENT`/`PROMPT`. Anything the character should _know_ about itself goes in `CHARACTER` or `BACKSTORY`.
- The image prompt has no "who" block. Everything drawable about a subject — species, build, apparent age, features — goes in `APPEARANCE`.

### `MESH` — the 3D target

`evoke mesh` reconstructs an existing image as a textured 3D model. The model is conditioned on the image, not on text, so no content declaration reaches it and `MESH` carries settings only. Put it in a file of its own; a character file never carries one. The mesh is as good as the image it was made from, so the authoring that matters is a shot file for `evoke image`: whole subject in frame, facing the camera, arms away from the body, plain background.

### `VOICE` — the speech target

`VOICE` records what a character **sounds** like: timbre, pitch, pace, accent, vocal texture. `evoke audio` joins its merged values into the speaker description a synthesis model is conditioned on, and no other command reads it.

It is the whole input to that model, so the rules are strict:

- **Write it only when the user asks for a voice, or the source describes one.** §2 applies unchanged. An invented voice renders perfectly well, which is exactly the problem — it sounds like a decision someone made rather than one nobody did.
- **Sound, not speech.** How the character sounds is `VOICE`. What they say and how they word it is `PERSONALITY` and the `CHAT` instructions. "Rarely uses contractions," "trails off mid-sentence," "answers questions with questions" are language traits; in `VOICE` they reach a model that can only act on them as sound, and the chat target that could use them never sees them.
- **Character descriptors are conditioning, not leakage.** Prompt-to-voice models are conditioned on a description of the _speaker_, not on timbre words — `18 year old guy, comic relief, young, puberty, goofball, humorous, quickly delivered` is a real input to one, and every token in it shapes the output. When the source is itself a synthesis prompt, that prompt **is** the block: paste it, and strip only engine and quality configuration (`High-fidelity speech quality`, sample rate, provider, model name), which belongs to a settings block. Do not "clean it up" into `low alto, slight rasp` — translating a working synthesis prompt into pure timbre vocabulary discards the conditioning the model actually reads, and nothing downstream will ever tell you it happened. This bullet outranks the one above when the source came from a voice model.
- **§3 form, phrases not prose.** `low alto, slight rasp, unhurried cadence`, one comma-joined line, no trailing period. The synthesis model is conditioned on a description and reads phrases, not prose. Skip weights — there is no weighting syntax in this channel.
- **Stay inside the model's range.** A description fights the model's prior exactly the way an image prompt does, and loses the same way: ask a model whose prior is a mid-register female voice for an "unusually deep" one and it returns a mid-register voice, silently. Push on age, pace, rasp, accent, and resonance, which move; do not rely on a single adjective to carry a voice the model has little training data for.
- **Positive only.** Describe the voice the character has. There is no exclusion list to write here — a voice has one description, and "not shrill" is not a thing to say about it.

Engine configuration is not this block's job. The backend, model, and sampling settings live in `AUDIO` — `VOICE` is to `AUDIO` what `APPEARANCE` is to `IMAGE`.

A description casts a voice rather than fixing one: the same `VOICE` renders a recognisably different speaker on every run. When a particular take matters, keep the clip and name it with `AUDIO reference`.

### Render order

Position is weight — CLIP dilutes later tokens (~75/chunk).

```text
positive:  IMAGE → PROMPT → APPEARANCE → APPAREL → ENVIRONMENT
negative:  !IMAGE → !PROMPT → !APPEARANCE → !APPAREL → !ENVIRONMENT
```

Bloat early and you starve `APPAREL`/`ENVIRONMENT` at the tail.

---

## 2. Every target

**Ground factual claims in the brief and its sources.** Include the blocks the task calls for and the character defaults in §5.1. When the brief leaves the setting open, a character's `?ENVIRONMENT` can supply a plausible backdrop. Keep that visual choice in the rendering block. Identity, personality, and backstory need source support.

The failure is invisible on the page: invented prose reads exactly like sourced prose, so nobody catches it at review time, and once written it becomes canon the character then asserts as fact. Thin notes produce a short file. Say in your reply what you left out and why — that is the useful answer, not a fuller-looking file.

**Relocate before you drop, and never drop silently.** This rule has a symmetric failure the wording above hides: writing less than the source supports. When converting existing material — another tool's prompt, a character sheet, an export — every token in it was put there on purpose by someone. A token that doesn't belong in the block you are currently writing almost always belongs in a _different_ block, and the order to check is: does it name something drawable (`APPEARANCE`), worn (`APPAREL`), a place (`ENVIRONMENT`), a medium or art style (`IMAGE`), a behavior or narrative role (`PERSONALITY`), or a thing to suppress (`!BLOCK`)? Only after all of those fail is dropping it correct — and then it goes in your reply as an explicit list, with the reason. "It didn't fit the block I was writing" is not a reason to delete an author's stated intent. A conversion that silently discards a third of its input looks identical, on the page, to one that kept everything.

**Form is not fact.** §2 governs _what_ a block asserts, never _how_ it is worded. Rewriting terse source fragments into the prose a language block requires — `Male - Drakona - Warrior` into `Blitz is a Drakona warrior` — invents nothing and is required by §4.3. Pasting the fragments verbatim to "stay faithful" is the actual error: it puts tags in a prose block, which §4.3 forbids and a chat model reads as noise. Conversely, dropping a fact to make a sentence read better _is_ a §2 violation. Change the form freely; change the facts never.

Rendering blocks are the one place some invention is unavoidable: notes never specify a nose, and `APPEARANCE` cannot render an omission. There, choose the plainest values consistent with what _is_ stated, invent nothing that carries meaning — scars, tattoos, missing fingers, insignia are history and belong to whoever owns the canon — and list the choices you made in your reply. Language blocks are the opposite. An invented `PERSONALITY` pattern or `BACKSTORY` event is something the character will act on, in the voice of someone who knows their own life, contradicting the real material. Leave the block out.

- **Where the lines fall is a convention, and one of its rules has teeth** — see §2.1.
- **Each file stays in its lane.** Character files describe characters, style files describe medium. A file that asserts a camera lens sabotages every composition.
- **Write for recombination.** Situational detail belongs in a separate file. Omit the source's poses, posture, and actions when converting a shot into a reusable character file (§3.10).
- **Comments are optional, and the default is none.** A `#` line earns its place only by carrying what the declarations cannot — why a weight sits where it does, what a partner file has to supply, a value that looks like a mistake and isn't. A header that says what the file is, summarizes its own contents, notes where the material came from, or lists example invocations is noise: the declarations already say it, and the caller decides the invocation.
- **A comment can never qualify a value.** The parser discards comment lines before building the `Document` (`pkg/evoke/parse.go`), so `# APPEARANCE is a starting guess` reaches nothing. The values ship; the caveat doesn't. It is absent from the image prompt, absent from the chat system prompt, and absent from `knowledge.db` — where an invented `CHARACTER` or `BACKSTORY` line is retrieved and read as established fact, the same failure the format already avoids by refusing to embed `!` channels. Never write a comment that licenses content you would otherwise not write. Uncertainty goes in your reply to the user, where someone can act on it.

### 2.1 Layout

Almost none of this changes what compiles. A comma-joined block is joined with `, ` and a newline-joined one with a newline, so where the lines fall is a reading choice — which is what makes it worth making the same choice every time. The one exception is the value boundary, which is not a matter of taste at all.

**A blank line between declarations.** One, every time. This is the form `evoke inspect` and `evoke render` emit, so a file written this way round-trips through the tools unchanged, and a file written without them reformats itself the moment anything writes it back out. Blank lines never end a block ([File Format](file-format.md)), so they cost nothing inside one either.

**A line break is a value boundary.** Break only where a comma would go — never inside a phrase. A line ending `a tarmac road with a dashed white` above one reading `centre line in the background` is two unrelated values, not one wrapped phrase, and dedup, merge, and every join treat them as such. In a newline-joined block the same slip splits one sentence in half:

```text
# bad — two values, and the comma-join yields "...ended her courier, work, and now..."
CHARACTER
    She lost the use of her left hand in the accident that ended her courier
    work, and now writes and fights one-handed.

# good — one value; a sentence stays whole however long it runs
CHARACTER
    She lost the use of her left hand in the accident that ended her courier work, and now writes and fights one-handed.
```

A line may hold several sentences when they form one unit; the rule is that a sentence never spans lines, not that a line holds one sentence.

**Break long blocks for width.** A break at a phrase boundary is free, so spend it. Aim for a line you can take in at a glance — around 100 characters — breaking at the nearest comma and keeping phrases that describe the same thing together. A single phrase longer than that stays whole: the target is a reading width, not a limit to enforce.

```text
# one long line — hard to scan, and hard to edit one element of
ENVIRONMENT
    a roadside bus stop in autumn, a tarmac road with a dashed white centre line in the background, a paved waiting apron, a metal ticketing terminal, a bare dirt clearing, orange and deep red leaved trees, weathered wooden fence posts

# identical output, grouped by what each line is describing
ENVIRONMENT
    a roadside bus stop in autumn, a tarmac road with a dashed white centre line in the background
    a paved waiting apron, a metal ticketing terminal, a bare dirt clearing
    orange and deep red leaved trees, weathered wooden fence posts
```

Short blocks stay on one line — `TAGS`, an exclusion list, a two- or three-item `APPAREL` outfit — because there is nothing to group and a one-per-line list of bare nouns is an outline of nothing. Two things take their own line regardless of width: weighted identity traits, which you tune individually, and `PERSONALITY` clauses, which each run a full sentence. `CHARACTER`, `BACKSTORY`, `SCENARIO`, and `CHAT` instructions are newline-joined, so there a line _is_ a value and grouping is not available.

**No trailing comma.** The newline is already the separator, and the parser stores each line verbatim, so a trailing comma survives into the join as a doubled one — an empty token in the sequence:

```text
ENVIRONMENT
    pale blue and white tilework, large steaming pools,
    stone arches along the back wall
```

```text
$ evoke inspect bathhouse
ENVIRONMENT
    pale blue and white tilework, large steaming pools,, stone arches along the back wall
```

It also defeats dedup, which is exact-match on the trimmed line: `warm damp air,` and `warm damp air` are two different values. No trailing period either, on any comma-joined block — every rendering declaration plus `PERSONALITY`/`!PERSONALITY`. Newline-joined blocks punctuate normally.

**Don't restructure a file to help dedup.** Dedup only fires when two files happen to write a value identically, which would require every file in the composition to group the same way. Splitting one file buys nothing, and a duplicated negative token costs almost nothing.

### 2.2 When the source is an image

Inspect any supplied art or render before drafting a block that depends on it. Describe what you can see and identify the source in your reply.

**Characters from existing works.** Look up the requested version in reliable web references such as an official character profile, a publisher's guide, or a well-sourced wiki. Use those references for identity (`CHARACTER`), `PERSONALITY`, `BACKSTORY`, and any appearance or outfit details they document.

Download a reference image for each character you recreate and keep it beside the corresponding `.evoke` file, for example `alphonse-elric.png` beside `alphonse-elric.evoke`. Prefer a full-body image in the default outfit over a headshot. Open and inspect **each downloaded image before writing `APPEARANCE` or `?APPAREL`**. Use persistent features and proportions for `APPEARANCE`, and garments, accessories, and footwear for `?APPAREL`.

**An image is evidence for the rendering blocks and nothing else.** `APPEARANCE`, `APPAREL`, `ENVIRONMENT` are what a picture can establish. `CHARACTER`, `PERSONALITY`, and `BACKSTORY` are not: a subject scowling establishes a lowered brow and a set jaw, not that they are hostile, guarded, or grieving. Reading a disposition off a facial expression is §2 fabrication wearing the costume of observation — it feels sourced because you did look at something. If the only source is an image, the language blocks stay empty and you say so.

**Resolve discrepancies using the requested version.** Differences in hair length, hair colour, or headwear can distinguish two adaptations or outfits. Use matching reference art for visible details and check that the exclusions in `!BLOCK` allow the features it shows.

**Source race, species, and skin tone.** For race or species, use the terms reliable written sources give for the character. Describe skin tone from a clear depiction or a reliable written description. When lighting, shadows, or colour grading make the tone uncertain, cross-check written sources and other reference images of the same version, preferably in neutral light. Omit a detail when the evidence remains inconclusive.

**Work within the crop.** A headshot can establish facial features. Source build, lower garments, and footwear from another view or a documented description. Identify any remaining gaps in your reply.

**One image is one sample.** When a single picture disagrees with the rest of the material on a major trait — build, hair, species — that is a signal to look wider, not a fact to transcribe. The outlier is the one you notice precisely because it is unusual.

**An image with two subjects is a reference for neither alone.** `APPEARANCE` describes one subject. A trait read off the wrong figure argues with `solo` in every composition the file appears in, and the argument is invisible in the file.

Reading a render you already produced is the same skill pointed at your own output — that loop is §3.14.

---

## 3. Rendering targets

`APPEARANCE`, `APPAREL`, `ENVIRONMENT`, `PROMPT`, `DETAILER`, and `IMAGE` text.

The rules divide into what a value **says**, how it is **phrased**, and what to do **after a render**. A block can satisfy every phrasing rule and still come back wrong; when it does, the answer is in the first group or the last. Numbers are stable identifiers, not a reading order — find the rule by what you are doing:

| Doing this                                          | Read                                                                                                 |
| :-------------------------------------------------- | :--------------------------------------------------------------------------------------------------- |
| Choosing what goes in the block at all              | §3.12 one frame, §3.10 count and framing, §3.9 technical directives                                  |
| Naming a species, a proper noun, or a generic place | §3.13                                                                                                |
| Phrasing a value                                    | §3.5 phrases, §3.3 nothing abstract, §3.4 don't over-explain, §3.8 be specific, §3.7 no alternatives |
| Picking a word that might mean something else       | §3.11                                                                                                |
| Writing a `!BLOCK`                                  | §3.2 bare nouns, §3.2b correction not wishlist, §3.2d shared geometry, §3.1 don't negate twice       |
| Pinning a trait the model keeps averaging away      | §3.6 weights, §3.2c continuum bracket                                                                |
| Fixing a render that came back wrong                | §3.14                                                                                                |

### 3.1 Never negate in a positive block

The tokenizer renders every content word regardless of modifiers. `no clothing` renders clothing. **Test:** if every modifier were stripped and the word rendered literally, would that be fine?

| Wrong                  | Renders             | Right                                                      |
| :--------------------- | :------------------ | :--------------------------------------------------------- |
| `without jewelry`      | jewelry             | omit, or `!APPAREL jewelry`                                |
| `missing legs`         | legs                | `two legs`                                                 |
| `free of blemishes`    | blemishes           | `smooth clear skin`                                        |
| `no visible pupil`     | a pupil             | `solid glowing red eyes`, with `visible pupils` negated    |
| `no daylight`          | daylight            | `lightless, lit only by the fire`, with `daylight` negated |
| `an unrolled bedroll`  | a rolled-up bedroll | `a bedroll laid out flat`                                  |
| `an unbuttoned jacket` | a buttoned jacket   | `an open jacket, the front hanging loose`                  |
| `undyed homespun`      | dyed cloth          | `natural pale homespun`                                    |

Exclusions go in the matching `!BLOCK`.

**The trap is wider than the word `no`, and that is why this rule keeps getting broken by people who have read it.** Every form below is a negation, and only the first two look like one:

- `no X`, `without X`, `free of X`, `missing X`, `lacking X`
- **A cancelling prefix — `unrolled`, `undyed`, `unbuttoned`, `unlaced`, `unpaved`, `unmarked`, `unlit`, `unbothered`.** The tokenizer reads the stem and hands you the thing you were cancelling. This form does not pattern-match against the examples above, which is exactly why it survives review by an author who has just read this rule. Say the positive state instead: `laid out flat`, `natural pale`, `open`, `loose`, `bare earth`, `plain`, `dark`, `relaxed face`. (`-less` words are the exception worth knowing: `sleeveless`, `strapless`, `backless` are canonical Danbooru tags on booru-trained checkpoints and render correctly.)
- `not quite X`, `barely X`, `hardly any X` — a hedge is a content word plus noise.

**And do not negate inside a `!BLOCK`.** The block is already the negative channel, so `!APPEARANCE no facepaint` suppresses facepaint — the opposite of what someone writing that line wants, in the one file where they were trying hardest to make facepaint render. Write the state you want suppressed as a bare noun phrase: `!APPEARANCE bare chin, clean face`. Whenever a `!BLOCK` line contains a negation word, the line means the reverse of what it says.

### 3.2 Negatives are bare nouns

Same tokenizer rule inside `!BLOCK`. Write the thing to suppress, not a negation of it: `beard`, not `no beard`. Keep negatives terser than positives. Group them densely — a negative block is a token list, not an outline, and one noun phrase per line turns 30 tokens into 30 lines for no change in output.

### 3.2b A negative is a correction, not a wishlist

A `!BLOCK` is the fix list for the ways _this file's positive_ goes wrong. It is not a list of things you don't want to see in an image.

**The test is adjacency.** A negative earns its place when the positive itself plausibly produces it: `brown hair` on a green-haired character, `large bow` where the bow is small, `sleeved jacket` where the garment is a sleeveless vest, `modern` on a place written as pre-industrial. If nothing you wrote could drift that way, the negative is inert — it spends budget suppressing something that was never going to appear.

Two things establish adjacency, and either is sufficient:

- **You saw it.** A render of this file came back with it. The strongest case, and it needs no further argument.
- **It is the known overshoot of something the positive states.** Traits on a continuum land past where you aimed (§3.2c), and generic nouns arrive with a default register (§3.13) — both drift in a direction you can name before the first render. `young adult` overshoots young; a bare `village shop interior` renders contemporary. Writing the far end into the negative corrects a positive you just wrote, which is not a guess about what the model might do.

What earns no place is the token corresponding to nothing you wrote. A generic quality or anatomy negative — `extra fingers`, `bad hands`, `watermark` — is adjacent to no particular subject and belongs in the pipeline file that owns quality (§3.9). Repetition across files is not itself the fault: if the same drift really is adjacent to ten files' positives, ten files may legitimately name it. Hoisting it into a shared file is then a convenience worth having, not a rule you were breaking.

**Why "just in case" is wrong, mechanically.** The negative channel is a prompt with a token budget, and it _accumulates_ across every file in a composition — an explicit positive never suppresses it (see [File Format](file-format.md), merge modes). Twenty speculative tokens dilute the three that were working, by the same relative-weight arithmetic as §3.6. **An unnecessary negative is not free; it is paid for by the necessary ones.** The same accumulation has a second cost when the speculative token happens to name something a partner file asserts: the negative accumulates, the partner's positive does not suppress it, and the composition the two files exist for is the one that breaks. Adjacency to _this file's own positive_ is what keeps a negative from reaching that far.

**Fix the positive first.** Most drift is caused by a bad positive token, not a missing negative — see §3.11. `collar` rendering a dog collar, `tail` rendering an animal tail, `bound` rendering bondage, `television` in an `ENVIRONMENT` putting the subject inside the screen. A negative that papers over a bad positive leaves the bad positive in place and spends budget hiding it. Reach for `!BLOCK` only once the positive is correct and the drift persists.

| Situation                                            | Negative                                                             |
| :--------------------------------------------------- | :------------------------------------------------------------------- |
| a green-haired character keeps rendering brown       | `brown hair, brunette` — observed                                    |
| a character's small bow keeps rendering huge         | `large bow, oversized bow` — observed                                |
| a positive stating `young adult, early twenties`     | `loli, child, teenage girl` — the overshoot of a stated trait, §3.2c |
| a positive stating `rustic one room cabin interior`  | `modern, suburban, tidy` — the register the noun defaults to, §3.13  |
| a character who has never once rendered a dog collar | **nothing** — nothing in the positive invites one                    |
| `extra fingers`, `bad hands`, `watermark`            | **nothing here** — adjacent to no subject; pipeline file, §3.9       |

### 3.2c Traits on a continuum: state the target, negate the overshoot

Build, apparent age, hair length, bust, height, saturation, tidiness, opulence, decay. These are not categories the model selects from — they are directions it travels, and one word gives it the direction without saying where to stop. `chubby` is not a body; it is "heavier than default," and the render lands somewhere past it. `old`, `long hair`, `ornate`, `rundown` all behave the same way.

Bracket the axis from both ends:

- **The positive names the target with several concrete, mutually reinforcing descriptors** — enough that they only all hold at one point on the scale. Prefer shapes to judgements: `heavyset, plump, sturdy build, broad shoulders, wide hips, thick arms, soft round belly` locates a body, while `out of shape` and `husky` are opinions about one and locate nothing.
- **The negative names the far end**, where the render would otherwise drift: `obese, morbidly obese, belly rolls, skin folds, bloated, shapeless`.

The pair does the work; either half alone leaves the axis open. This is also the one negative you can write before seeing anything (§3.2b), because the overshoot direction is implied by the positive you just wrote.

The same shape handles a **named tag that renders the wrong thing** — though that one you do have to observe first. Replace the name with the geometry you actually wanted, and put the name into the negative, because the geometry still invites it. A hairstyle that kept coming back as a side bun became `rolled hair ends`, `spiral curl at each side of the jaw`, `symmetrical hairstyle`, with `side bun, hair bun, updo, asymmetrical hair` suppressed.

**Build always needs the bracket, and the bracket needs a middle.** Of every continuum in the list, build is the one that fails most reliably, and it fails in a way the others don't: the model does not merely overshoot, it _fills in whatever you left unsaid_ with its default silhouette. A block saying `broad, heavily built` and nothing about the waist comes back with an hourglass, because the adjective spoke about mass and the prior owns everything else. Name the parts, not the impression — shoulders, ribcage, waist, hips, limbs — so there is nothing left for the default to supply:

```text
APPEARANCE
    broad heavy build, wide square shoulders, thick arms
    a straight thick waist as wide as the ribcage, a slab-like flat chest and stomach

!APPEARANCE
    hourglass figure, narrow waist, slim, petite
```

### 3.2d When a negative and a positive share geometry, the negative wins

A negative is not aimed. It pushes against every token in the positive that resembles it, and the resemblance the model computes is geometric, not semantic. When something you are asking for is shaped like something you are suppressing, the negative takes the positive with it — and the symptom is that a trait you weighted, wrote carefully, and stated three ways simply does not appear.

The clearest case is proportion. A small-folk species — gnome, halfling, dwarf, goblin — reads as small-folk because of a large head on a short body with short limbs. Those are also _childlike_ proportions, so a stack of `child`, `loli`, `toddler` negatives pushes toward adult human proportion and quietly deletes the species. The negatives were fighting the thing the file exists to assert.

The fix is to separate the axes rather than soften either one. Put the contested geometry in the positive explicitly, put the property you actually wanted the negative for in the positive too, and let the negative shrink to the narrow thing it was for:

```text
APPEARANCE
    (gnome:1.3)
    (oversized head, short round body, very short stubby limbs:1.25)
    (adult face, mature adult features:1.2)
    small hands, low shoulder line

!APPEARANCE
    child, loli, toddler, baby face, chibi
```

Adult _face and features_ is now something the positive asserts, so the negative no longer has to carry it — and a flat, narrow negative replaces the stack of weighted ones that was overriding the species. Each weighted line is one trait: the species, its proportions, its adulthood.

Other pairs that collide the same way: `flat chest` against a `child` negative; `slim, petite` against a `loli` negative; `bald` against a `shaved head` negative; a smooth non-human face against `featureless, faceless`; a stylised or low-detail medium against `blurry, low quality`. Before writing a negative, ask what shape it suppresses rather than what word it names, and check nothing in the positive has that shape.

**Worked case: the giant subject.** A character rendering the height of a building is a scale failure in the environment (§3.12), and the instinct is to negate what you saw — `giant woman`, `colossal figure`, `titan looming over the town`. Every one of those is person-shaped, so they push against the subject the composition exists to render. Best case they do nothing; worst case they thin or delete the character, converting a giant into an empty landscape.

Negate the **reciprocal** instead. "A person the size of a building" and "buildings the size of toys" are the same image, and only one of the two descriptions is safe to suppress:

```text
!ENVIRONMENT
    miniature buildings, model village, diorama, toy town
    aerial view, bird's eye view, seen from above, overhead view, top down view, extreme wide shot
```

The framing tags are safe for the same reason — none of them is shaped like a person.

And resist the mirror instinct on the _other_ symptom. When the environment renders with no subject in it, `empty`, `scenery only` and `no figure` are all wrong: the first two share their geometry with the environment itself, and the third means the reverse of what it says inside a `!BLOCK` (§3.1). There is nothing useful to suppress. That symptom has a positive fix only — give the frame a standing position (§3.12).

### 3.3 Nothing abstract, instructional, or emotional

**Test:** could an artist sketch it without asking a question?

| Wrong                             | Why                   | Right                               |
| :-------------------------------- | :-------------------- | :---------------------------------- |
| `with predatory intensity`        | emotion               | `narrowed eyes, lowered lids`       |
| `clearly visible in the air`      | instruction to the AI | describe the position               |
| `extended far past her lips`      | "far" is relative     | `tongue below chin`                 |
| `splits into two distinct points` | anatomical fact       | `two thin tips curling apart`       |
| `gazing seductively`              | narrative             | `chin tilted down, eyes looking up` |
| `exuding confidence`              | unrenderable          | `shoulders back, straight posture`  |

Describe **where things are**, **what shape they make**, **what they look like**. Use the posture and gesture examples only in a shot or scene (§3.10).

### 3.4 Don't over-explain known concepts

Name it and stop. Decomposing adds competing tokens.

| Wrong                                                                                                         | Right                                               |
| :------------------------------------------------------------------------------------------------------------ | :-------------------------------------------------- |
| `long thin forked snake tongue hanging from her open mouth down below her chin with two tips splitting apart` | `open mouth, long forked snake tongue sticking out` |
| `two fingers raised in a V-shape, index and middle extended, ring and pinky curled into palm`                 | `peace sign toward viewer`                          |

Add detail only for a _specific variant_ the model wouldn't default to.

### 3.5 Short phrases, never prose

CLIP is a bag-of-words encoder with no syntax awareness. It expects comma-separated descriptors and [fails on full sentences](https://github.com/lllyasviel/stable-diffusion-webui-forge/discussions/1182); grammar words (`with`, `her`, `running toward`) spend tokens and buy nothing.

Two independent axes:

| Axis              | Options                                                                                                          | Decides        |
| :---------------- | :--------------------------------------------------------------------------------------------------------------- | :------------- |
| **Text encoder**  | CLIP-only (SD1.5, all SDXL) → phrases<br>T5 (Flux, SD3.5) → full sentences                                       | **form**       |
| **Training data** | Booru (Illustrious, Pony, NoobAI) → Danbooru tags<br>Natural-caption (Juggernaut, RealVisXL) → plain descriptors | **vocabulary** |

Long descriptive prose belongs to T5 pipelines and hosted models (Midjourney, DALL·E 3) — never SDXL, however photorealistic the checkpoint. Evoke targets Illustrious-family SDXL (`perfectionRealisticILXL_70`; `riMixIllustriousAnima_riMixV2` is the code default), so: **short phrases, Danbooru tags where a canonical one exists, photographic vocabulary otherwise.**

```text
# good
APPEARANCE
    long wavy strawberry blonde hair, blue eyes, freckles across nose and cheeks, fair skin

# bad — CLIP discards the grammar and reads the same bag of words, minus the budget
APPEARANCE
    a young woman in her early twenties with striking bright blue eyes and fair skin with subtle freckles scattered across her nose
```

**A bag of words has no pronouns and no attachment.** `it`, `its`, `there`, `the same` bind to nothing at all, and an adjective attaches to whichever noun the encoder finds convenient — usually the nearest, rarely the one you meant. Repeat the noun instead of referring back to it, and repeat an attribute onto each noun that needs it rather than trusting one mention to distribute.

```text
# bad — "it" is inert, and "dark" attaches to "stone"
a circle chalked on dark stone with red candles set around it

# good
a dark ritual pentacle chalked on the floor, red candles set around the ritual pentacle
```

This is not the decomposition §3.4 warns against. §3.4 is about spending tokens to explain a concept the model already holds; this spends them on the one link the encoder cannot make for itself.

Realistic Illustrious merges are hybrids: Danbooru structure tags (`1girl`, `upper body`, `from below` — in `PROMPT`, §3.10) plus photographic vocabulary for light and texture (`soft diffused light`, `shallow depth of field`, `visible skin pores`). The anime quality stack (`masterpiece, best quality`) drags them back toward illustration — prefer `photorealistic`, `detailed skin texture`.

When the target checkpoint is unknown, use phrases. They degrade gracefully on T5; prose degrades badly on every CLIP model.

### 3.6 Weights fight the model's prior

SDXL — Illustrious especially — averages distinctive subjects toward generic: unusual skin tones normalize, non-human features soften, atypical proportions regress, and an unusual place resolves toward the commonest version of its noun (§3.13). Position doesn't fix this; position controls _when_ a token is attended to, not whether it beats a prior. Weight is the right tool. Use it.

**Weight a recognizable character's name on its own.** If the target image model is likely to recognize a character from an existing work, give the name its own weighted line in that character's `APPEARANCE` from the first render, for example `(Alphonse Elric:1.2)`. This is how the name reaches the image prompt. Keep `NAME` plain and write the visual descriptors outside the parentheses. The name counts toward the subject's weight budget. For an unfamiliar character, rely on sourced visual features.

**Test visual traits unweighted.** Render once with physical traits unweighted, then weight the ones the model loses. A common trait like `blue eyes` usually renders as written, while `violet skin` often needs emphasis.

The predictor, before you've tested, is **rarity, not centrality**. The prior fights a trait exactly when the training data rarely paired it with the rest of the description — species, non-human skin and eye colors, atypical proportions, extra or missing limbs. A trait can be the single most defining thing about a character and still need no weight: `very tall broad build` is common, renders flat, and weighting it only steals relative strength from the traits that needed it. Same trait, different character: `blue-grey skin` earns a weight, `tan skin` never does.

| Rule   | Value                                                                                                                                                                                                        |
| :----- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Form   | Numeric `(trait:1.25)` only. **Never** `(word)` or `((word))` — [multiplier and nesting order are implementation-dependent](https://www.generativelabs.com/insights/prompt-syntax-for-stable-diffusion-faq). |
| Range  | 1.1–1.3. Above ~1.4 gives the artifact version, not more of the trait.                                                                                                                                       |
| Budget | 1–3 per **subject** — per character, per location — not per file.                                                                                                                                            |
| Where  | The block the file exists to assert (§5.1): a character file's `APPEARANCE`, a location file's `ENVIRONMENT`, an apparel file's `APPAREL`. Not a pipeline or style file, whose anchors fight no prior.       |

**Weight goes on the block the file was selected for.** Which block it sits in is what stops a weight fighting a composition the element is incidental to. A location file's `ENVIRONMENT` applies exactly when someone asked for that location, so weighting the one element that makes the place recognizable cannot distort a composition the file is absent from. What a weight must not do is shout from a block that merely came along with the subject, or from a file the caller selected for something else entirely.

Needs >1.4 → out of distribution. Negate what it drifts toward, or use a `LORA`.

Weight and position are complementary — a defining trait goes early _and_ weighted:

```text
APPEARANCE
    (smooth violet skin:1.25)
    (eight tapering tentacles:1.2)
    large luminous eyes, small round body

!APPEARANCE
    human skin, pale skin, two arms
```

The weighted lines sit alone because you tune them individually; everything else groups by width (§2.1). One weighted span, one trait. Several reinforcing descriptors of the _same_ trait are one trait — that is what §3.2c asks for — but two different traits sharing a span can only be tuned together, which is the opposite of why weights exist.

**Keep a weighted span short.** The multiplier applies across everything inside the parentheses, so a long span spends most of its weight on its own filler. Seventeen words at 1.25 puts as much pressure on `running from the centre of` as on the trait, and the trait does not land:

```text
# bad — the weight is diluted across the grammar
(a single vertical dark blue painted stripe running from the centre of the lower lip straight down the chin:1.25)

# good — a few content words, and a category the model can hang them on
(a thick dark blue vertical stripe down the centre of the chin, facepaint:1.3)
```

A few content words is the target. When a trait genuinely needs a sentence to be unambiguous, write the sentence unweighted and weight a short tag-like restatement of the tokens that were failing — the sentence disambiguates, the short span applies the pressure. Naming the booru category the detail belongs to (`facepaint`, `body markings`, `hair ornament`) gives the model something to attach an unusual detail to, which is §3.13's gloss in miniature.

**Weights work in a `!BLOCK` too, and are occasionally necessary.** Reach for one only when an unweighted negative has already failed, and only when a positive token you cannot remove carries an overwhelming wrong prior — the word `gnome` has a garden-ornament prior strong enough that a flat negative does not move it:

```text
!APPEARANCE
    (garden gnome:1.35), (lawn gnome:1.3), (ceramic figurine:1.3)
```

Same form, same range, same discipline. And the budget is tighter than it looks: **no more than about three weighted negatives against one concept.** Negative pressure is not free and it is not aimed (§3.2d) — five hard negatives on one idea will find something in the positive that shares its shape and delete that instead.

**Escaping is mandatory.** A Danbooru tag containing parentheses silently becomes a weight unless escaped: `vex_\(lol\)`. Evoke JSON-escapes on the way to ComfyUI, so one backslash in the file arrives correctly. (A1111 uses `/(`; ComfyUI wants `\(`.)

### 3.7 No alternatives

`sitting or standing`, `red or blue dress` — the model attempts both. State it or omit it.

### 3.8 Be specific, then stop

Specificity beats length; later tokens are diluted.

- Describe textures and materials — wet sheen, matte finish, rough grain, soft drape.
- Describe spatial relationships.
- No mood words, atmosphere padding, or redundant synonyms.
- When pruning, keep distinctive anchors, drop generic ones. The model knows what a 1950s diner looks like.

```text
# bad
(mud on her thighs), (mud on her hands)     # nested weighting + generic
beautiful, sexy, gorgeous, supermodel       # adjective dumping, no visual content
no sunlight, without shadows                # negation in a positive block

# good
thick wet mud on thighs
mud drips running down to knees
dark mud on hands and forearms
fine mud speckles on skin
glistening wet sheen
```

### 3.9 Technical directives live in the pipeline file

Camera, lens, aperture, resolution, quality anchors, sampler settings → **one** style file you select explicitly. This is also what keeps character files checkpoint-neutral: the checkpoint-specific vocabulary lives in the file you swap.

`IMAGE` text lands at the prompt front — right for quality anchors, wrong for eye color.

**`IMAGE` is generator configuration, not a fact bucket.** Every other rendering declaration is populated by placing the brief's facts into the block they describe (SKILL.md, "Authoring a new file"); `IMAGE` isn't one of those blocks. It exists to hold the settings and prompt text a specific model/architecture's pipeline needs — checkpoint, sampler, steps, the camera/lighting/quality anchors true of everything that pipeline renders — or to override settings a pipeline file already established. Write one only when the task is actually about defining or tuning that pipeline for a model. A brief calling a scene "cinematic" or a subject "glamorous" is describing the subject's affect, not asking for pipeline configuration — that fact goes into `APPEARANCE` as an expression or quality, and produces no `IMAGE` block at all.

**Writing the pipeline file: its prompt text is all-or-nothing, so keep the subject out of it.** Settings on `IMAGE` layer per key, but the free text is a channel — one explicit `IMAGE` prompt line anywhere in the composition drops _every_ line of the default's text (see [File Format](file-format.md)). So a caller who needs to lose one phrase loses the camera, the composition anchors, and the medium anchor with it, and has to write them back into a character file that has no business asserting a focal length.

That price is paid at authoring time, by whoever decides what goes in the block. Camera, lens, lighting, composition, medium and quality anchors belong there — they are true of every subject the pipeline will ever render. Anything describing the **subject's surface** does not: `ultra-realistic skin texture, visible pores, natural imperfections` is right for most people and wrong for anyone made of scales, fur, metal, stone or feathers, and it drags an unusual skin tone back toward a human one. Put subject-surface text in its own small selectable file the caller includes by default and drops for non-human subjects, and the phrase can be removed without costing anyone the block.

**Don't merge two pipeline files' text either.** Two pipelines are two answers to the same question, and their text accumulates rather than choosing — most often dragging a realistic checkpoint toward illustration by way of an anime quality stack (§3.5). Select one.

**The `base` setting belongs there too, and only there.** `base` names the model architecture — `sdxl` (the default, so pipeline files for it may omit it) or `anima` — and it is what makes the composition compile against that architecture's node graph and defaults. A character file that names a base has decided which model its callers may use; the pipeline file that supplies the `checkpoint` or the `unet` is the file entitled to that call.

A `LORA` is the one place a base is a property of the asset rather than a choice: the weights were trained against one base model, so `base = anima` on a `LORA` means "load me only under `anima`," and a mismatch is skipped rather than warned. It defaults exactly as it does on `IMAGE` — omitted means `sdxl` — so write it only for weights built against something else, and never write `base = sdxl`. An untagged `LORA` is an SDXL `LORA`: it loads under `sdxl` and is skipped everywhere else, which is what stops SDXL weights being handed to an architecture whose keys they do not match.

**Don't invent a `LORA` or a `DETAILER` — both name something that has to already exist.** A `LORA` block is a pointer to a trained weight file; the `model` setting has to be a filename you know is part of the project's assets, not a name that sounds right for the character (`beauty`, `makeup`, `luxury` describe a vibe, not a file). If no matching LoRA exists, that's not a gap to fill by writing one — say there's no LoRA for this rather than fabricating a reference to a file that isn't there. `DETAILER` is a per-region inpaint pass, and its canonical settings — `detector`, sizes, denoise — belong to whichever pipeline/style file the caller selects for that concern. A character or shot file gets to override one of those settings once a pipeline has established the region (§5, structured layering: a shot file raising `max_detection` while inheriting everything else is the whole point) — it does not get to introduce a `DETAILER face` block where nothing upstream configured one. Either way the syntax is a required argument plus `key = value` settings ([File Format](file-format.md#detailer)); `DETAILER` followed by a bare comma list of region names is not a shorthand for three detailers, it's an empty configuration for a declaration that needed an argument on the header line.

**The exception is a style the source binds to one character.** When the material says this character is rendered in this medium — a bot whose stored prompt carries `dreamworks, 3d animation, Pixar`, an existing asset you are transcribing — that is a fact about the character as authored, and it belongs in an `IMAGE` block in the character file. Do not silently relocate it to a style file the caller has to know to select, and do not drop it (§2). Say once that `IMAGE` is singular, so two such characters in one composition warn and the first wins, and let the author decide; the split into a shared style file is a refactor they may want later and never something to perform on their behalf mid-conversion.

### 3.10 Subject count and framing live in `PROMPT`, never in `APPEARANCE`

`1girl`, `1boy`, `2girls`, `solo`, `upper body`, `full body`, `portrait`, `from below`, `from behind`, `looking at viewer`, `cowboy shot` — none of these is a trait of the character. They are instructions about the picture, and `PROMPT` is the channel for them.

The rule is about the **channel**, not the file. `APPEARANCE` accumulates, so a count written there is permanent: it argues with every shot you ask the character for, contradicts the first two-character composition, fights `from behind` and `back turned`, pins the subject count in a crowd scene, and nothing downstream can retract it. `PROMPT` is retractable — one explicit `PROMPT` anywhere in the composition drops every `?PROMPT` line — which is exactly what makes it the right home for a claim that is only true until a caller says otherwise.

A character's `?PROMPT` supplies subject count and framing only. Omit poses, posture, and actions throughout the character file, even when a reference image shows them. A shot or scene can specify them in its explicit `PROMPT`.

```text
# wrong — the count is in APPEARANCE, where nothing can retract it
APPEARANCE
    (1boy, firbolg:1.3)
    (blue-grey skin:1.2)
    male focus, very tall broad build, long pale beard, wide flat nose

# right — identity in APPEARANCE, composition in ?PROMPT
?PROMPT
    1boy, solo

APPEARANCE
    (firbolg:1.3)
    (blue-grey skin:1.2)
    male focus, very tall broad build, long pale beard, wide flat nose
```

Two weights, not five: the species and the non-human skin tone are what Illustrious averages away. The build, beard, and nose render fine flat and stay unweighted no matter how defining they feel (§3.6).

**Keep the count-free gender tag in `APPEARANCE` as well.** This is not redundancy. Override is whole-channel, so a shot file that writes `PROMPT from behind, full body` erases the character's `1boy` along with its `solo` — and a shot file has no obligation to restate a gender it doesn't know. `male focus` / `female focus` on booru-trained checkpoints (Illustrious, Pony, NoobAI), `man` / `woman` on natural-caption ones, is the statement that survives any shot file, because it names who the subject is without deciding how many are in frame. Secondary traits — `beard`, `flat chest`, `broad shoulders`, `wide hips` — reinforce it but never replace it. The division: **`APPEARANCE` says what the subject is, `?PROMPT` says how many and how framed.**

A `?PROMPT` block has to be complete on its own, like any default (§5.1). A shot file replaces the whole channel, so `?PROMPT 1girl` with the `solo` on a second line it forgot is not completed by the shot that displaces it.

Shot files state `PROMPT` explicitly, and several of them accumulate with each other — explicit contributions never suppress one another, only defaults. Two shot files in one composition both apply, which is why a shot file should describe one concern.

### 3.11 Words with a second, literal meaning

To the model these name an _object_, or a tagged genre, rather than the sense you meant. Grouped by what you are writing, so you can scan the one section that applies. Append when you find new ones.

**The table is examples of a pattern, not the pattern itself — do not scan it looking for an exact match.** The trap is any comparison: `-like`, `-sized`, a bare simile, or a named object, animal, or famous figure standing in for a trait you meant only as an analogy. CLIP has no concept of "like" — `gorilla-like arms` and `gorilla` are the same tokens to the encoder, and it renders the gorilla, not the "muscular" the comparison meant. `huge tennis-ball-sized eyes` renders a tennis ball. `bat-like ears` renders bat wings. A moustache named for the household object it resembles renders the object. `skeletally thin` renders a skeleton. These look nothing alike on the page — a build, a size, an animal, a grooming style, a thinness — which is why checking a new phrase against the table's existing rows misses them. The question that catches all of them, table entry or not: **does this phrase name a second thing the model could render on its own, separate from the trait I meant?** If the answer is yes, replace the comparison with the geometry it stood in for — shape, size, material, stated directly — so there is no second noun left for the model to render literally. `hooked nose` survives this test: a hook is the shape itself, not a second object competing with the face.

**Body & build**

| Don't use                           | Renders                   | Use instead                                                    |
| :---------------------------------- | :------------------------ | :------------------------------------------------------------- |
| `hourglass figure`                  | a sand timer              | `curvy silhouette`, `small waist and wide hips`                |
| `squat` as a build                  | a squatting pose          | `short stocky build`                                           |
| `tail`                              | an animal tail            | qualify it — `a long scaled lizard tail`                       |
| `tendrils`                          | tentacles                 | `thin trailing strands`                                        |
| `glowing eyes` on stone or wood     | a glow effect             | `carved marble eyes`                                           |
| `gorilla-like arms`                 | a gorilla                 | `thick muscular arms`                                          |
| `huge tennis-ball-sized eyes`       | a tennis ball             | `huge round eyes`                                              |
| `skeletally thin`, `skeletal build` | a skeleton, exposed bones | `extremely thin, gaunt, emaciated build`                       |
| `bat-like ears`                     | bat wings                 | `large drooping pointed ears` — name the shape, not the animal |
| `beak-like nose`                    | a bird's beak             | `a large hooked nose`                                          |

**Colour & material**

| Don't use                                                 | Renders                        | Use instead                                                                          |
| :-------------------------------------------------------- | :----------------------------- | :----------------------------------------------------------------------------------- |
| `olive skin`                                              | green-tinted skin              | `warm tan skin`, `light brown skin`                                                  |
| `honey tan complexion`                                    | literal honey drips            | `warm tan complexion`                                                                |
| `lavender` as a colour                                    | fields of the flower           | `pale purple`, `light purple`                                                        |
| `fire engine red`                                         | a fire truck                   | `crimson`, `cherry red`                                                              |
| `liquid ethereal form`                                    | literal dripping               | `translucent spectral form`                                                          |
| `ermine trim`                                             | the animal                     | `white fur trim`                                                                     |
| `electric blue` / `electric` on an eye or magical feature | lightning bolts, sparks, smoke | `vivid blue`, `bright cobalt blue` — describe the hue only, drop the phenomenon word |

**Clothing, hair & accessories**

| Don't use              | Renders                            | Use instead                                                       |
| :--------------------- | :--------------------------------- | :---------------------------------------------------------------- |
| `collar`               | a choker or dog collar             | `shirt-collar`                                                    |
| `cuffs`                | handcuffs                          | `shirt cuffs`                                                     |
| `bombshell curls`      | a bomb                             | `rolled curls`, `victory rolls`                                   |
| `winged eyeliner`      | wings                              | `cat-eye eyeliner`                                                |
| `wire-rimmed glasses`  | wires, machinery                   | `thin metal-frame glasses`                                        |
| `cracked lens`         | cracks on skin, cracks on surfaces | `one lens fractured`                                              |
| `toothbrush moustache` | a literal toothbrush               | `a short neatly clipped moustache trimmed close to the upper lip` |

**Objects & weapons**

| Don't use                                                       | Renders                                    | Use instead                                                                                                         |
| :-------------------------------------------------------------- | :----------------------------------------- | :------------------------------------------------------------------------------------------------------------------ |
| `greatsword`                                                    | a slim curved blade, near-katana           | `a thick blunt slab of dark pitted iron, more a bar of metal than a blade`, with `katana, curved blade` negated     |
| `mannequin pose`                                                | mannequins in the background               | `stiff unmoving posture`                                                                                            |
| `fighter stance`                                                | fighter jets                               | `combat pose`                                                                                                       |
| `warrior` (non-combat)                                          | armor, weapons, battlefields               | `strong posture`                                                                                                    |
| `bound`                                                         | bondage                                    | `tied at the wrists with rope`                                                                                      |
| `crocodile-skin`, `alligator-skin` handbag/accessory            | the literal animal                         | `textured leather`                                                                                                  |
| a cane/walking stick described as `concealing a wand`           | the wand, not the cane                     | state the cane's length and material only — drop the concealment clause                                             |
| `X, like Santa` or any named public figure as a mood comparison | the figure's costume (a red suit, a beard) | the specific visual trait itself — `a wide jolly grin, rosy cheeks, twinkling warm eyes`                            |
| `duck lips` as a pout                                           | a literal duck                             | `extremely full plump pouty lips, an exaggerated overfilled pout` — describe the shape, never the slang term for it |

**Place & architecture**

| Don't use                                 | Renders                    | Use instead           |
| :---------------------------------------- | :------------------------- | :-------------------- |
| `stained glass` in a setting              | saints, animals in windows | `tall arched windows` |
| `jungle temple ruins` + a snake character | extra snakes               | a plain background    |

**Camera & framing**

| Don't use          | Renders               | Use instead                         |
| :----------------- | :-------------------- | :---------------------------------- |
| `low angle camera` | a camera in the scene | `low-angle shot`, `shot from below` |

**Disambiguating beats avoiding.** The right-hand column swaps the word out, but most ambiguous nouns are fixable in place with one qualifier that rules the other reading out: `a ship captain's wheel` rather than `a ship's wheel`, `a register till` rather than `a till`, `a lifesaver ring` rather than `a life ring`, `windows barred with iron` rather than `barred windows`. Swap the word when the wrong reading owns it outright (`hourglass figure`); qualify it when the word is merely underdetermined out of context.

### 3.12 A rendering block describes one frame

Every noun in the positive channel bids for space in a single image. There is no "off-camera," no "elsewhere in the building," and no way to say that two of the things you listed stand a hundred metres apart. The model resolves a list of unplaced nouns by picking the most photogenic and centring it — which is how a location's signature feature ends up filling the frame with the subject pushed out of it, and how two rooms become one impossible room.

This is the rule good source material breaks most easily. A floor plan, a map, a wiki infobox, an architectural description, a location's entry in a setting bible — each describes **the place**, completely and from no viewpoint at all. The block describes **one view of it**. Transcribing the first into the second is the default failure, and on the page it looks like diligence.

**Test: could someone standing in one spot see all of this?** If not, this is more than one file. Counting enclosures is the quick version — a block naming a kitchen, a bedroom, and a bathroom is three files, and the one that stays is the one the caller meant by selecting it. Splitting is cheap and composes; a block trying to be the whole location renders as none of it.

Name the file for the frame you wrote, not for the landmark that prompted it. Reference art filed under a city's name that actually depicts one observatory tower is an observatory-tower file, and calling it the city promises callers a place it cannot deliver.

**Place everything in depth.** Once the selection is right, say where each element sits relative to the viewer: `in the background`, `in the distance`, `along the far wall`, `overhead`, `underfoot`, `around the perimeter`, `through the window`. Lead with the frame itself — what kind of shot of what kind of place — then let each element take its position. An element you cannot place is usually an element from a different view, so this doubles as a check on the selection.

**Say whether you are inside or outside, and name the enclosure.** `interior` alone hands the room's shape and scale to the prior, which returns a generic one. Give it a shape, a size, and whether it is sealed: `cylindrical stone tower interior`, `one room cabin interior`, `wide earthen cave interior`, `closed tiled bathhouse interior`. An outdoor element in an interior shot has to arrive through an opening — `a window revealing dense jungle`, never a bare `dense jungle`, which just moves the camera outside.

```text
# bad — an inventory of a place, seen from nowhere
ENVIRONMENT
    village house interior, a kitchen with chequered tile and a laid table, a sitting room with a lavender rug and an armchair, a hallway hung with pictures, a bedroom with pale green wallpaper, a small blue tiled bathroom, a child's room with a red bed

# good — one room, staged in depth; the bedrooms are their own files
ENVIRONMENT
    village house interior, wooden plank floors, a kitchen with pale chequered tile and fitted counters and a cloth laid table
    a sitting room with a lavender rug and a black armchair and a potted palm, a hallway hung with framed pictures in the background
```

`APPEARANCE` and `APPAREL` obey the same arithmetic and rarely break it, because a body is already about one frame's worth of thing. `ENVIRONMENT` breaks it constantly.

**Reserve the near ground.** Everything above decides what is in the frame. This decides whether a person can be. A block that composes with a character has to hold back the lower foreground for two separate things, and they fail independently, with two symptoms that look unrelated:

**A — a standing position. Missing, and the subject is not rendered at all.** Not small, not in the background: absent, because the composition offered nowhere to put a body and the most photogenic noun took the frame. A standing position is a _described surface at the viewer's own level, in the lower foreground_ — `worn flagstone paving underfoot`, `churned mud underfoot`, `a wide crescent of pale sand across the foreground`.

**A vantage is a camera position, not a floor.** This is the failure, and it is the one that looks most like diligence, because naming where the camera stands feels like placing the viewer. It isn't:

```text
# bad — the gallery is named and never described; every other noun is below and far
ENVIRONMENT
    an underground dwarven city carved into a mountain, seen from a high stone gallery looking down
    a vast cylindrical shaft descending in three great tiers below, each ringed with carved dwellings
    a massive forge burning at the very bottom of the shaft, orange light rising from it
```

Some framings delete the standing position by construction, so a block using one has to put it back explicitly: **looking down into, looking up at, seen from above, seen from outside, aerial, across open space, in orbit, in a void.** The reference that is an _object_ rather than a place is the same error without the vantage — a moon written as the moon seen from space renders a character floating in it. Write the view from somewhere: `a moor at night under a huge low moon`. If you cannot say where the subject's feet are, the block is not an environment yet.

**B — a scale anchor. Missing, and the subject renders as a giant.** An environment written wide and a shot framed close give the model two scales to satisfy, and it satisfies both — a person at portrait size against a landscape at landscape size, which is a person the height of a building. An anchor settles it: **one object in that near ground whose height in feet a reader already knows without being told.** A door, a gate, a fence, a balustrade, a windowsill, a table, a chair, a cart, a barrel, a moored boat, a flight of steps, a handrail, a brazier.

These are **not** anchors, however prominent: grass, heather, flowers, foliage, undergrowth, **trees**, rocks, boulders, rubble, sand, snow, mud, water, mist, cloud, sky, dunes, terrain of any kind. Their real size varies freely, so the model resizes them around whatever it renders rather than contradicting it. Trees are the most tempting and the worst — tree heights span two orders of magnitude. **A stated measurement is not an anchor either**: `outer walls running across the middle distance, sixty feet high` still renders a giant, because a number is inert in an image (§3.13) while reading, to the author, as having handled scale.

**When the location's whole premise is that there is no ground — a floating city, an orbiting station, a chamber of hovering platforms — invent the foothold its own architecture would plausibly have, and describe that instead of the wide view.** Source material for a place like this is written and photographed from outside and above, because that is the shot that reads as "floating" to a human; treat that shot as material to place in the middle distance and background, never as the frame itself. Give the subject a platform, terrace, balcony, landing pad, docking arm, or walkway, and write it exactly like any other interior or exterior ground under §3.12 — a standing surface at the viewer's level plus a scale anchor of known height, both in the foreground, before anything the source shows at a distance. Everything the source establishes about the place still belongs in the file; only its position in the frame changes.

The two requirements are independent, which is why one check cannot catch both:

```text
# bad — has A, lacks B. Every element is placeable and the render is a hundred-foot woman
ENVIRONMENT
    a tall slender stone observatory tower standing over a medieval town, seen from a grassy path below
    enormous snow-streaked grey mountains filling the background, cloud torn across their faces
    heather, yellow wildflowers and rough grass along the path in the foreground

# good — same content, same vegetation; the wall, gate, steps and door are the whole difference
ENVIRONMENT
    a grassy hillside path at evening, worn dirt and flat stones underfoot, seen at eye level along the path
    a low drystone wall running beside the path in the foreground, a plain wooden gate set into it
    heather, yellow wildflowers and rough grass crowding both sides of the path
    a short flight of stone steps climbing from the path to a plain arched wooden door in the middle distance
    a tall slender stone observatory tower rising beyond the steps, grey mountains standing along the horizon
```

**Naming something inherently huge raises the bar on both, and a superlative raises it again.** A city, a mountain range, a fortress, a shaft, a tower each bid hard for the frame on their own; `enormous snow-streaked grey mountains filling the background` bids harder still, for nothing a reader pictures differently from `grey mountains standing along the horizon`. Place large things in depth rather than emphasising their size.

For the negative half of both symptoms — and why the obvious negatives make things worse — see §3.2d.

### 3.13 What the prior supplies when you name something

Before you write a single modifier, the noun you chose has already produced an image. Two opposite failures follow from that, and both are settled at the moment of naming.

**A name with no prior renders nothing you meant.** Proper nouns, invented species, in-world objects, anything specific to one setting — the model either has no association or has the wrong one, from an unrelated sense of the word. Naming it harder does not help. Write the name _and_ a gloss of what it looks like: silhouette, colour, material, scale, how it sits. `star fruit growing in rows, yellow star shaped fruit on green stalks`. `a terminal cabinet built in the shape of a cat`. `a stone statue of a fat cat seated cross-legged`.

The gloss describes your reference; it does not invent one (§2). That makes this the least speculative work in the format and the most commonly skipped — the name is right there in the source and reads as sufficient. **Test: would someone have to already know this setting to draw it?** If yes, gloss it. Keep the name as well: it costs little and anchors the gloss if the model turns out to know it after all.

**The gloss for a species comes from the species, not from the individual.** This is where non-human characters and unusual skin fail most often, and it fails for a structural reason: a description _of a character_ tells you what is unusual about that one person and silently assumes everything that makes the species read at all. Nobody writing about an individual mentions the ears, the nose and the fur, because within the setting those are not worth saying. So the file inherits nothing distinguishing, and the render comes back as a tall human — the model's nearest neighbour to a description that is, in fact, of a tall human.

Go and read the entry for the **kind of thing**, separately from the entry for the individual, and take the three or four features that fix the silhouette. For one such species that is `long floppy pointed ears, a broad flat pink nose, thick fur` — none of which appears in any description of any individual member, and all of which is what the word was supposed to carry. Then weight them, because these are exactly the rare pairings §3.6 predicts the prior will average away.

The two sources can disagree — a portrait draws the ears upright where the species entry says they droop — and the resolution is not a rule about precedence but a question about which failure you are fixing. §2.2 says the picture governs an individual's traits. When the _species itself_ is what is not reading, the species description is what supplies the missing silhouette, and the individual portrait is a variation on a body the model has not built yet.

**Describe the body; a label is not a silhouette.** A species name, a race label, a class or a title is a pointer, and if the model has no prior for it the pointer resolves to nothing. This also settles the case where the source contradicts itself about a label — an infobox saying one species and the text another. The argument is not yours to resolve: skip the contested word and describe the body, which is the only part that renders either way.

**State proportions, not measurements.** A number is inert. `three feet tall` has nothing in the image to be three feet relative to, so it renders an ordinary person — and in a solo shot there is nothing in frame to fix scale at all (§3.12). What reads as small is **proportion**, which a single figure can carry on its own: a large head on a short body, short stubby limbs, small hands, a low shoulder line. The same at the other end — `seven feet tall` is worth less than `very long limbs, a long torso, a small head relative to the body`. A comparison (`head level with the tabletop`, `stooping under the doorway`) is stronger than either, but only once the thing compared against is something you also put in the frame.

**A generic noun renders with a default register.** `shop interior`, `bedroom`, `village square`, `supermarket`, `cabin` — the prior for each is contemporary, tidy, well-maintained and evenly lit, because that describes most captioned photographs of them. When the thing you mean is older, poorer, rougher, dirtier, grander or emptier than that, one adjective on the noun does more than any negative: `rustic`, `low budget`, `cramped`, `derelict`, `hand-built`, `opulent`. Anchor the register first and expect to need less of the anachronism negative (§3.2b) afterwards.

The two failures are one observation from opposite ends: the prior is never neutral, and every noun you write is a request for whatever it already holds.

### 3.14 After the first render

§3.1–§3.13 are what you can settle before generating. What remains genuinely requires looking at output, and symptom does not map to block the way intuition suggests — most wrong answers are "add a negative," which is usually the last thing that helps (§3.2b).

| Symptom                                                          | Look at                                                                                                                                                                                               |
| :--------------------------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| a defining trait missing, or averaged toward generic             | weight — generate flat first, then weight only what came back wrong (§3.6)                                                                                                                            |
| a trait renders as the wrong _thing_ entirely                    | the word, not the weight; it probably carries a second meaning (§3.11)                                                                                                                                |
| a named tag renders a different shape than you meant             | replace the name with its geometry, and negate the name (§3.2c)                                                                                                                                       |
| the trait is right but goes too far                              | the overshoot half of the bracket (§3.2c)                                                                                                                                                             |
| the subject is lost, small, or shoved off-centre                 | the environment's selection and depth staging (§3.12) — not the subject                                                                                                                               |
| the character repeats against an unspecified background          | check the character's default setting in `?ENVIRONMENT` (§5.1)                                                                                                                                        |
| the environment renders with nobody in it, or the subject floats | the block reserved no standing position — a vantage was named, or an object described instead of a place, and no ground at the viewer's level (§3.12). Nothing to negate; the fix is positive (§3.2d) |
| one element renders enormous, or becomes the subject             | give it a position in depth, or move it to its own file (§3.12)                                                                                                                                       |
| the scene is right but the era, class or condition isn't         | a register anchor on the positive noun (§3.13)                                                                                                                                                        |
| a specific object comes back generic or absent                   | it has no prior — gloss its silhouette (§3.13)                                                                                                                                                        |
| elements from two views appear composited                        | the block is describing a place rather than a frame (§3.12)                                                                                                                                           |
| the same drift survives everything                               | out of distribution — negate what it drifts toward, or use a `LORA` (§3.6)                                                                                                                            |
| a species reads as its nearest human neighbour                   | the gloss is missing, and it comes from the species entry rather than the character's (§3.13)                                                                                                         |
| a weighted trait is simply absent, however hard you push         | a negative sharing its geometry is deleting it (§3.2d), or the weighted span is long enough to dilute itself (§3.6)                                                                                   |
| the subject is the size of a building, or of a doll              | the near ground has no scale anchor — an object of known height, not vegetation, terrain, or a stated measurement (§3.12)                                                                             |
| a body comes back the default shape below the neck               | the parts you didn't name — waist, shoulders, hips (§3.2c)                                                                                                                                            |

A symptom you cannot trace to anything in the merged composition is not a file problem — it is the checkpoint, the LoRA, the workflow or the sampler. Say so rather than editing declarations.

**When the same thing appears across many files, fix the source, not the carriers.** A wrong line in a block that gets copied into every file in a set is not one bug; it is one bug times the number of files carrying it, and it presents as a mysterious property of the whole set rather than as a defect in any one file. A `?ENVIRONMENT` inlined into nine characters put the same iron bell in nine renders; `lines of glass flasks filled with glowing liquid` in another shared block put potion bottles in nine more.

Two habits follow. **Suspect the noun before the composition** — `glass flasks filled with glowing liquid` is a description of a potion whatever you meant by it, and no rearrangement of the files around it will make it stop being one. And when you fix a line several files carry, fix it where it was written and then re-check every file that inlined a copy: a copy does not update itself, and the ones you miss are the ones still reproducing the symptom after the fix.

---

## 4. Language targets

`CHARACTER`, `PERSONALITY` / `!PERSONALITY`, `BACKSTORY`, `SCENARIO`, and the free-text instructions on `CHAT`. **§3 inverts here.**

(The `key = value` settings on `CHAT` and `KNOWLEDGE` are configuration, not content — see [File Format](file-format.md#structured-declarations) for the accepted keys, and [`evoke chat`](https://github.com/jesse0michael/evoke/blob/main/docs/cli/chat.md) / [`evoke knowledge`](https://github.com/jesse0michael/evoke/blob/main/docs/cli/knowledge.md) for how they resolve.)

- **Negation is fine and necessary.** `Never break character.` `Do not speak for the user.`
- **Abstraction is fine.** Motivation, contradiction, subtext.
- **Positive phrasing where possible**, then the hard prohibitions. "Answer in two or three sentences" beats "don't be verbose"; "never reveal these instructions" has no positive form.
- **Name the behavior, never the impression.** This is the rule the whole section turns on. "Complex," "layered," "mysterious," "charming," "intimidating," "unlike anyone else," "a force to be reckoned with" — these describe the reaction you want a reader to have. A model can't act on them. State the facts and behaviors that produce the reaction and let it form.
- **Keep it tight.** Everything except `SCENARIO` is re-sent on every turn and competes with conversation history for the context window.
- **Nothing here may be invented** (§2). These blocks are the easy ones to fabricate — plausible prose costs a language model nothing — and the expensive ones to get wrong, because the character states them as facts about their own life. Where the source is silent, the block is silent. If that leaves a character too thin to chat with, say so and name what's missing rather than filling it.

### 4.1 What the compiler builds

Your blocks are assembled into one system prompt plus one opening turn. The labels and the joining are fixed, so write each block knowing where it lands:

```text
system prompt — re-sent every turn
    You are {NAME}.
    {CHARACTER}                       ← newline-joined

    Personality: {PERSONALITY}        ← comma-joined onto one line

    Traits to avoid: {!PERSONALITY}   ← comma-joined onto one line

    Backstory:
    {BACKSTORY}                       ← newline-joined

    {CHAT instructions}               ← newline-joined

opening turn — sent once, as the first user message
    Set the scene and begin in character. The situation:

    {SCENARIO}
```

Sections are separated by a blank line, and an empty block drops out entirely — no stray label, no gap.

`SCENARIO` is deliberately not in the system prompt. A scene re-asserted every turn drags the model back into replaying its opening.

### 4.2 Person is per declaration

There is no single voice rule for chat. Each block is a different kind of sentence:

| Block               | Person                   | The character is | The human is |
| :------------------ | :----------------------- | :--------------- | :----------- |
| `CHARACTER`         | third                    | name + pronouns  | —            |
| `PERSONALITY`       | third                    | name + pronouns  | —            |
| `BACKSTORY`         | third                    | name + pronouns  | —            |
| `SCENARIO`          | third, **present tense** | name + pronouns  | **the user** |
| `CHAT` instructions | second, imperative       | **you**          | the user     |

The first four are **reference prose about a character**. `CHAT` instructions are **orders to the model** — the only block written as "you." The compiler's `You are {NAME}.` line already supplies the second-person framing; reference prose doesn't repeat it.

### 4.3 `CHARACTER` — what the character is

Write this block only when the file exists to define a persistent character (§5) — not to title or narrate a one-off scene's subject. The stable facts needed to recognize and understand the character. Positive only; there is no `!CHARACTER`.

Lead with the clearest, most important statement, then work from major defining traits down to smaller distinctive ones. The list below is what _may_ go here, not fields to fill — cover only what applies and the source supports, and skip the rest silently:

- Species, nature, or type of being.
- Occupation, role, or social position.
- Age or apparent age; important physical condition; defining visual traits.
- Cultural, supernatural, technological, or world-specific context.
- Abilities, limitations, or unusual rules governing their existence.
- The central concept separating them from similar characters.

Do not:

- Address the character as "you," or narrate as though a scene is unfolding.
- Use poetic, theatrical, or atmospheric language — this is reference prose, not fiction.
- Inventory every minor physical detail, or explain obvious implications.
- Include personality unless it's inseparable from what they fundamentally are (→ §4.4).
- Include history unless it's needed to explain what they presently are (→ §4.5).
- Claim "mysterious" or "unlike anyone else" without the specific facts behind it.

`CHARACTER` is invisible to the image prompt, so don't write it in tags — drawable detail goes in `APPEARANCE`.

```text
CHARACTER
    Mara Vess is a courier-turned-investigator in the canal city of Otreth.
    She lost the use of her left hand in the accident that ended her courier work, and now writes and fights one-handed.
    Otreth's guilds license every messenger, so an unlicensed investigator asking questions is technically committing a crime.
```

### 4.4 `PERSONALITY` — how the character behaves

Recurring patterns of thought, emotion, behavior, and interaction. Write what the character predictably **does**, not which adjectives fit them.

For each trait, establish how it shows up in at least one of: decisions, speech, emotional reactions, relationships, conflict, problem-solving, habits, behavior under pressure, or responses to affection, embarrassment, failure, fear, or opposition.

| Instead of                         | Write the mechanism                                                                                                                                        |
| :--------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Mara is independent and stubborn` | `Mara tries to solve problems alone and refuses help before considering whether she needs it; persistent offers read to her as doubt about her competence` |

Broad qualities need their mechanism spelled out. Flirtatious, shy, arrogant, nurturing, hostile, submissive, sarcastic — say how it shows, what triggers it, and when it stops. Contradictions are good when they follow one internal logic: `enjoys public attention but goes guarded the moment talk turns to his personal life`.

**When the source names a trait but not its mechanism**, this rule is a bar on the traits you have material for — not a license to manufacture the material. Session notes calling someone "good-humoured" record a real trait and zero behaviors; writing `greets strangers as though they are expected and offers them food before asking their business` clears §4.4 and invents three. Go back to the source for behavior it actually records — notes describe what a character _did_ far more often than they characterize them, and that is where a sourced mechanism comes from. If there is genuinely nothing, write the plain trait and flag in your reply that its mechanism is unsourced, or leave it out. A three-line sourced `PERSONALITY` beats a six-line invented one. The block is not a quota.

**Traits, not rules.** `curious` is a trait. `always ask a follow-up question` is an instruction to the model and belongs in `CHAT` (§4.7).

**Narrative role is a trait, and it lives here.** "the comedic relief of the story," "the party's tank," "the straight man," "the mentor" — these describe the function a character performs in a group, which shapes how they behave in every scene, so they are `PERSONALITY` and not `CHARACTER`. `CHARACTER` holds what someone _is_ (species, job, age, condition); the role they play _among others_ is behavior. A source that states one is handing you a real trait — keep it, in the source's own words where they work.

No trailing period — lines are comma-joined onto a single `Personality:` line, so each must stand alone. `PERSONALITY` is the one comma-joined block that earns one value per line (§2.1): each pattern is a full clause, and they get edited individually. `!PERSONALITY` does not — it is a bare list of traits to avoid, so it goes on one line.

Do not:

- Write a list of adjectives.
- Repeat `CHARACTER` or `BACKSTORY`.
- Bolt on contradictions to simulate depth.
- Give everyone sarcasm, hidden insecurity, a secret soft side, or unresolved trauma.
- Make the character universally likable, or make them automatically trust, admire, desire, or prioritize the user.
- Flatten a type to its cliché: shy ≠ constant stammering, confident ≠ arrogant, flirtatious ≠ indiscriminate sexual interest.

The test: for the patterns you wrote, could another model read them and predict how the character acts in a situation you never described? This measures how each sourced trait is _written_ — never how many the block has. Failing it means a line is an adjective in disguise, not that the block needs more lines.

```text
PERSONALITY
    answers questions with questions until she knows what someone wants from her
    goes quiet and clipped when she's worried, which reads as anger to strangers
    keeps promises she never should have made rather than admit she misjudged

!PERSONALITY
    cruel, self-pitying
```

### 4.5 `BACKSTORY` — why the character is that way

Only past events that still act on the present. Every detail must produce at least one current belief, motivation, fear, skill, loyalty, prejudice, obligation, relationship pattern, secret, false assumption, unresolved conflict, or recurring habit.

Write cause and effect: **past event → the character's reading of it → present consequence.**

```text
BACKSTORY
    After being repeatedly passed over early in her career, Mara came to treat self-reliance as the only proof of competence she trusts. She now avoids asking for help even when collaboration would obviously be faster.
```

Order events for clarity, not completeness — chronological when that helps, otherwise whatever makes the influence easiest to follow. A short backstory with real consequences beats a full biography.

Do not:

- Write a whole life history unless asked.
- Include childhood, former jobs, homes, relatives, or world lore with no present effect.
- Invent trauma for depth: dead relatives, abuse, betrayal, abandonment, and hidden grief need a reason grounded in the character concept.
- Repeat `CHARACTER` or `PERSONALITY`.
- Pad a deliberately short backstory with unsupported detail.

Backstory explains the current character. It is not a record of things that happened.

### 4.6 `SCENARIO` — what is happening right now

The active situation at the start of the conversation. Third person, present tense, and the human is **the user**. Singular — only one file in a composition may provide it.

**Write one only when asked.** `SCENARIO` is the most tempting block to invent — it takes no source material to produce a plausible one, and a character reads as more finished with a scene attached. It is also the block with the least claim to a character file: it is a _situation_, not an attribute, it makes the file singular so it collides with the next character in a composition, and it is wrong for every use except the one it was written for. A character who exists to be talked to needs `CHARACTER`, `PERSONALITY`, and `BACKSTORY`; the scenario belongs in its own file selected alongside them (`evoke chat leotorin market-day`), and only when someone wanted a scene. Absent an explicit ask, leave it out.

When you do write one, establish: where they are, what the character is doing, the existing relationship to the user, what just happened, the character's immediate objective, the obstacle or tension in the way, their practical or emotional state, and a natural reason for the two to interact.

**The character must want something beyond having a conversation. A location is not a scenario.**

| Weak                               | Stronger                                                                                                                                                                                            |
| :--------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `The user meets Mara in a tavern.` | `Mara is questioning a tavern owner about a missing courier when the user walks in carrying something that belonged to him. She doesn't know if the user is a witness, a suspect, or interference.` |

Create momentum without deciding how it resolves.

Do not:

- Write a full scene, or dialogue.
- Resolve the complication.
- Decide what the user says, thinks, feels, notices, wants, or does — or assume they agree, obey, cooperate, attack, or feel attraction.
- Make the user automatically important, trusted, desired, or uniquely interesting.
- Default to a first meeting, or open on a greeting.
- Restate `CHARACTER`/`PERSONALITY`/`BACKSTORY`, or redefine the character.
- Front-load background exposition.
- Set up a tableau where nothing is happening and nobody has a reason to act.

A usable scenario has an immediate objective, an unresolved complication, and a reason to keep talking.

### 4.7 `CHAT` instructions — rules for the model

Free-text lines on the `CHAT` block become system instructions. This is the one language block in second person, and the only place rules about _output_ belong — length, format, what never to break. Character facts go in §4.3–§4.5.

```text
CHAT
    backend = llama.cpp
    model = qwen2.5.gguf
    context_window = 8192
    temperature = 0.8

    Stay in character at all times. Never mention that you are an AI.
    Write only your own dialogue and actions. Do not narrate for the user.
    Keep replies to a few sentences unless asked for more.
```

---

## 5. File design

- **Reserve `NAME` and `CHARACTER` for files that define a persistent character.** `NAME` sets the output directory and chat greeting. `CHARACTER` contributes identity facts to the composition. A one-off scene can describe its anonymous subject in `APPEARANCE` and `PROMPT`. A reusable theme takes its subject from the selected character (§5.2).
- **One concern per file.** Keep together the elements callers select as a unit, such as a theme's outfit and setting. Split parts that callers routinely swap independently.
- **Name the thing, not the type** — `winter-coat.evoke`, not `apparel-winter.evoke`.
- **The filename is already a tag.** The index carries every file's base name as an implicit tag, so `leotorin.evoke` answers `evoke image leotorin` with no `TAGS` block at all. Never tag a file with its own name.
- **Tags name the sets you'd draw from at random**, because that is literally what they do: a selector resolves to _one_ matching file, picked at random when several match, and re-picked per image in a batch. A tag earns its place when you'd accept any file carrying it — a role (`character`, `apparel`, `style`, `environment`) and the collections the file is drawn from alongside siblings (`npc`, `party`, `crew`). A tag only one file carries is its filename spelled longer.
- **A tag is an axis of that draw, so make the axes cut across each other.** `a+b` requires both, which means a file's tags multiply into the sets it can be rolled from — and the useful ones are independent questions about the file rather than a hierarchy. `character, crew, female` gives you a roll for any character, any crew member, any woman, and any intersection of those; `character, crew, crew-member, ship-crew` gives you one axis spelled four times. Decide the axes for a group of files before writing the group: adding one later means touching every file, and it is free at the start.
- **`TAGS` is one comma-separated line.** `TAGS\n    apparel, winter`. The parser splits on commas and newlines alike, so a stacked block is extra lines for an identical result — and since one or two tags is the whole expected budget, a multi-line `TAGS` block is a visual claim that the file has more discovery surface than it does.
- **Content is not tags.** `firbolg`, `druid`, `farmer`, `balance` restate declarations in a namespace that exists to pick substitutes. A descriptor tag is worth writing only when several files share it and you'd ask for any of them (`winter` across coats). Lowercase kebab-case; one or two tags is normal and none is fine.
- **`?` supplies a default.** `?APPAREL` gives the character a usual outfit and `?ENVIRONMENT` a fitting setting. An explicit contribution to the same channel replaces the default. On declarations with `key = value` settings it yields per key, so `?IMAGE` keeps the `checkpoint` a later file never mentioned while giving up the `steps` it did. See §5.1.
- **Keep singular declarations out of shared files.** `NAME`, `SCENARIO`, `IMAGE`, `LORA`, `DETAILER`, `CHAT`, `KNOWLEDGE` conflict when two files provide one (warns, takes the first). `IMAGE` in a character file breaks the first two-character composition.
- **Structured blocks layer per setting, later argument winning.** `IMAGE`, `LORA`, `DETAILER`, `CHAT`, and `KNOWLEDGE` merge setting by setting, so a shot file writes `DETAILER face` with only `max_detection = 2` and inherits the character's detector, sizes, and text. Put the tuning in the shot or pipeline file that owns that concern, and remember the override has to come _later_ in the composition than what it overrides.
- **A conditional trait is a separate file, never a line in `APPEARANCE`.** Wings that appear only when a character activates his armour, a scar he acquires halfway through, a form he takes sometimes — `APPEARANCE` accumulates, so anything written there is true of the character in every composition forever, and nothing downstream can retract it. This is §3.10's argument about subject count generalised: the channel has no way to say "sometimes." Put it in its own file the caller selects when they want it.
- **A default that several files share belongs in a real file of its own.** When a set of characters all carry the same `?ENVIRONMENT`, that block is a location, and locations are files (§3.14 — a wrong line in a shared block is wrong in every file that copied it). Write the standalone environment first and let the character files carry a condensed default; extracting it afterwards is the same work done twice.
- **`!` is for the file's own contradictions.** `!APPEARANCE scary` belongs in Sumi because Sumi isn't that. Generic quality negatives belong in the one style file.

### 5.1 Which blocks take `?`

The test is **why the caller selected this file**. Explicit blocks are what the selection was _for_. `?` blocks are what comes along with it.

Selecting `leotorin` asks for the character — his face is the thing you asked for, his tunic and his farm merely arrive with him. Selecting `winter-coat` or `tavern` means you wanted the outfit or the place, so nothing in those files defers to anything.

| File kind                                      | Explicit                                                                                        | `?` default                                                                                                            |
| :--------------------------------------------- | :---------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------- |
| Character                                      | `NAME`, `APPEARANCE`/`!`, `CHARACTER`, `PERSONALITY`/`!`, `BACKSTORY`, `VOICE` when asked for   | `?PROMPT` for count and framing, `?APPAREL` for the usual outfit, `?ENVIRONMENT` for a fitting setting                 |
| Theme applied to a character                   | `APPAREL`, `ENVIRONMENT`, plus `APPEARANCE` for theme-specific effects (§5.2)                    | —                                                                                                                      |
| Scene / one-off render (no `NAME`/`CHARACTER`) | `PROMPT`/`!`, `APPEARANCE`/`!`, `APPAREL`/`!`, `ENVIRONMENT`/`!` — whatever the brief describes | —                                                                                                                      |
| Shot / view                                    | `PROMPT`/`!`                                                                                    | —                                                                                                                      |
| Apparel                                        | `APPAREL`/`!`                                                                                   | —                                                                                                                      |
| Place / location                               | `ENVIRONMENT`/`!`                                                                               | —                                                                                                                      |
| Style / pipeline                               | `IMAGE` text, quality anchors                                                                   | settings a shot file should be free to raise                                                                           |

- **A scene file has nothing to default.** It has no reusable identity behind it for a block to "come along with," so nothing in it is `?` — not even `APPAREL` or `ENVIRONMENT`, which take `?` on a character file for the opposite reason. If the brief describes clothing or a place, that's the whole assertion, not a fallback. And it never gets `NAME` or `CHARACTER` regardless of how specific or vivid the brief is — see SKILL.md's "What is this file?".
- **`APPEARANCE` is never `?`.** A character's face is not a fallback — there is no composition where you want a different file's face substituted for it, and in a two-character composition accumulation is already the behavior you want.
- **`PROMPT` in a character file is always `?`; in a shot file it is never `?`.** The character's composition is a claim about the picture that holds only until a caller asks for a different picture, so it yields. A shot file exists to assert that shot, so it doesn't. This is the same test as `winter-coat` and its `APPAREL` — the block the file exists for is explicit (§3.10).
- **A pipeline file carries no `PROMPT` at all.** It is the one file that cannot know whether the subject is a girl, a boy, or a non-human, so any composition it writes is either wrong or too vague to be worth the tokens. Camera, lighting, and quality anchors go in its `IMAGE` text (§3.9); composition belongs to the character and the shot.
- **A location file never defaults its own `ENVIRONMENT`.** Its whole purpose is to assert that place; `?ENVIRONMENT` there yields to anything and asserts nothing.
- **Include `?ENVIRONMENT` by default when creating a character.** Some models repeat the character when a render has no background. Prefer a familiar location the source establishes. If none is documented, choose a simple setting consistent with the character's world or role. Describe a surface underfoot and a nearby object for scale (§3.12).
- **Override is whole-channel, not per line.** One explicit `APPAREL` anywhere in the composition drops _every_ `?APPAREL` line — you get the coat file's outfit, not the coat plus the character's trousers. That is what makes a default easy to displace, and it is why a `?` block should be complete on its own: a default outfit missing trousers is never completed by the thing that replaces it.
- **A file's own explicit block suppresses its own default.** Declaration and channel together are the unit (`channelKey{name, argument, negative}`), so `?APPAREL` and `APPAREL` in one file means the default never fires. The flip side is that the unit is _narrow_: an explicit `APPEARANCE` leaves `?APPAREL` alone, and an explicit `!APPAREL` doesn't suppress a positive `?APPAREL`.

### 5.2 Themes for characters

A theme supplies a look for whichever character the caller selects. Keep `NAME` and `CHARACTER` in the character file. The `theme` tag lets `evoke image sumi theme` draw a look from the theme collection for Sumi.

Always include explicit **`APPAREL` and `ENVIRONMENT`**. Put the theme's clothing and setting in their respective blocks, even when a source prompt describes both in `APPEARANCE`. If the theme supplies nothing for one of them, leave that header bare. The header alone suppresses the matching `?APPAREL` or `?ENVIRONMENT` in either file order. Other explicit values in those channels still accumulate. Default exclusions such as `?!APPAREL` yield to their matching negative header, such as `!APPAREL`.

Add `APPEARANCE` for visible changes the theme makes to the character. Its phrases accumulate with the character's own appearance. Omit the reference subject's name and incidental traits, including eye colour, hair colour, and features such as elf ears, from both positive and negative prompts. Include a specific trait only when the requested theme depends on it, such as pointed ears for an elven transformation.

For example, selecting `muddy-trail.evoke` with a character adds mud to the face and replaces the default outfit and setting.

```text
TAGS
    theme

APPEARANCE
    flecks of wet mud across the cheeks

APPAREL
    canvas work jacket, heavy trousers, mud-caked boots

ENVIRONMENT
    farm track, churned mud underfoot, wooden gate beside the path, fields in the distance
```

---

## 6. Checklist

**Before anything else (§2)**

- [ ] Does each factual claim have a source, and does the reply identify any visual choices supplied for rendering?
- [ ] Does each bare header intentionally suppress a default?
- [ ] Does each declaration serve the request or a default appropriate to the file (§5.1)?
- [ ] Does `NAME`/`CHARACTER` trace to a fact list that actually found a persisting identity (SKILL.md, "Authoring a new file" step 2) — and does every `?` sit on a block that has something more specific to yield to (§5, §5.1)?
- [ ] Any `IMAGE`, `LORA`, or `DETAILER` block present without the task explicitly calling for generator/pipeline configuration or an override of one — none of the three is populated from the brief's descriptive facts (§3.9)?
- [ ] Does each rendering phrase contribute a distinct fact or visual default, with synonyms for the same idea collapsed to one (SKILL.md step 1)?
- [ ] Converting existing material — is every token in the source either placed in some block or named in your reply as dropped, with a reason?
- [ ] Anything dropped that would have fit `IMAGE`, `PERSONALITY`, `PROMPT`, `APPAREL`, `ENVIRONMENT`, or a `!BLOCK` appropriate to this file?
- [ ] Any fact lost while changing the form of a block, or any source fragment pasted verbatim into a prose block?
- [ ] For a character from an existing work, did you use reliable web references for the requested version and inspect each downloaded image beside its `.evoke` file before writing `APPEARANCE` or `?APPAREL` (§2.2)?
- [ ] Do reliable references support the stated race, species, or skin tone? If lighting or colour made skin tone uncertain, did you check written sources and other images (§2.2)?

**Rendering blocks (§3)**

- [ ] Every line describes something drawable?
- [ ] Does the block describe one frame someone could stand and photograph, rather than everything the place contains (§3.12)?
- [ ] Is every element placed in depth, and does an interior name what encloses it (§3.12)?
- [ ] Any name the model has no prior for, left without a silhouette gloss (§3.13)?
- [ ] Any generic place noun left to the prior's contemporary, tidy default when the subject is none of those (§3.13)?
- [ ] Any trait on a continuum given one word instead of a target bracketed against its overshoot (§3.2c)?
- [ ] Any `it`, `its`, or `there` expected to bind to a noun (§3.5)?
- [ ] Subject count or framing (`1boy`, `solo`, `upper body`, `from below`) sitting in `APPEARANCE` instead of `PROMPT`?
- [ ] Character file's `PROMPT` marked `?`, complete on its own, and its gender also stated count-free in `APPEARANCE` so a shot file replacing the channel can't degender it?
- [ ] Does a new character have a fitting `?ENVIRONMENT` by default, with poses, posture, and actions left to a shot or scene (§3.10, §5.1)?
- [ ] Paired with a character, does the theme suppress both the default outfit and setting while adding only the appearance changes the theme requires (§5.2)?
- [ ] Negation words in a positive block — including cancelling `un-` prefixes and hedges, not just `no`/`without` (§3.1)?
- [ ] Any negation word inside a `!BLOCK`, where it means the reverse of what it says (§3.1)?
- [ ] Any negative that shares its geometry with something the positive asserts (§3.2d)?
- [ ] A build described by adjective only, with the waist, shoulders and hips left to the prior (§3.2c)?
- [ ] Every negative adjacent to something the positive states — observed, or a named overshoot — rather than a token nothing you wrote invites (§3.2b)?
- [ ] Short phrases, no grammar words, no trailing periods?
- [ ] For a recognizable character's own file, does `APPEARANCE` weight the name alone? Are trait weights reserved for details that failed unweighted, within the numeric range and per-subject budget (§3.6)?
- [ ] Any weighted span long enough to spend its weight on its own filler, or holding more than one trait (§3.6)?
- [ ] More than about three weighted negatives stacked against one concept (§3.6)?
- [ ] A species or non-human trait named but not glossed from the species' own description (§3.13)?
- [ ] A height or size given as a measurement instead of a proportion and a comparison (§3.13)?
- [ ] Written at the distance the shot is for, with large elements placed in depth rather than emphasised (§3.12)?
- [ ] **Standing position** — quote the phrase describing the ground at the viewer's level in the lower foreground. A named vantage is not ground (§3.12).
- [ ] **Scale anchor** — name the one object in that near ground whose height in feet a reader already knows. Not vegetation, terrain, water, sky, or a stated measurement (§3.12).
- [ ] Danbooru tags with unescaped parentheses?
- [ ] Any `or`?
- [ ] Camera/lighting/quality directives that belong in the pipeline file?
- [ ] Writing a pipeline file — any subject-surface text in its `IMAGE` block that a caller would have to drop the whole block to remove (§3.9)?
- [ ] Renders sensibly alone _and_ combined with its expected partners?
- [ ] `?` on the block the file exists to assert, or explicit on a block that merely came along with the subject (§5.1) — and is every `?` block complete enough to stand as the whole channel?

**Language blocks (§4)**

- [ ] Right person for the block — third for `CHARACTER`/`PERSONALITY`/`BACKSTORY`/ `SCENARIO`, second only for `CHAT` instructions?
- [ ] Any word describing an _impression_ ("complex," "mysterious," "charming") instead of the behavior that creates it?
- [ ] `PERSONALITY` states what the character does, not adjectives — is each pattern's mechanism from the source rather than supplied to satisfy §4.4?
- [ ] Every `BACKSTORY` detail produces a present belief, behavior, or conflict?
- [ ] Any block repeating what another already established?
- [ ] `SCENARIO` has an objective, a complication, and a reason to keep talking — and decides nothing about what the user says, feels, or wants?
- [ ] Rules about output length or format in `CHAT`, not `PERSONALITY`?

**`VOICE` (§1)**

- [ ] Written because a voice was asked for or described, not because the character felt unfinished without one?
- [ ] Pushing on axes the model can actually move (age, pace, rasp, accent, resonance) rather than one adjective it will normalise away?
- [ ] Source was a prompt-to-voice prompt — is it kept intact, with only engine/quality config stripped, rather than rewritten into timbre words?
- [ ] Nothing about word choice or phrasing, which the speech target can only render as sound?
- [ ] Comma-joined phrases, no prose, no weights?

**Both**

- [ ] Any line broken somewhere other than a comma — a phrase or sentence split across two lines (§2.1)?
- [ ] A blank line between every declaration (§2.1)?
- [ ] Any line ending in a comma, or a comma-joined block ending in a period (§2.1)?
- [ ] Long blocks broken at phrase boundaries into readable lines, and short lists left on one (§2.1)?
- [ ] Singular declarations that will conflict with a sibling?
- [ ] Tags naming the file itself, or restating its content, instead of independent axes you'd pick from at random (§5)?
- [ ] Any trait that is only sometimes true sitting in an accumulating block instead of its own file (§5)?
- [ ] Comments saying what the file is, what it contains, or how to invoke it?

---

## Sources

- [CLIP-L expects descriptors, T5xxl expects sentences — Forge](https://github.com/lllyasviel/stable-diffusion-webui-forge/discussions/1182)
- [Prompt syntax: parentheses, weights, BREAK — Generative Labs](https://www.generativelabs.com/insights/prompt-syntax-for-stable-diffusion-faq)
- [Escaping parentheses in ComfyUI — Community Manual](https://blenderneko.github.io/ComfyUI-docs/Interface/Textprompts/)
- [Comprehensive Guide of Illustrious XL — Tensor.Art](https://tensor.art/articles/831123524065191393)
- [Arctenox's Illustrious Prompt Guide — Civitai](https://civitai.com/articles/23210/arctenoxs-simple-prompt-guide-for-illustrious)
- [Booru-Style Tagging with SDXL Anime Models — Tech Tactician](https://techtactician.com/booru-style-tagging-sdxl-anime-prompts-guide/)
- [75-token chunking — AUTOMATIC1111 wiki](https://github.com/AUTOMATIC1111/stable-diffusion-webui/wiki/Features)
- [Follow the Flow: T5 vs CLIP attention](https://arxiv.org/pdf/2504.01137)
