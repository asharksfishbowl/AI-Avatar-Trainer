# MetaHumans + AI Avatar Trainer

## Short answer

**Yes — MetaHumans work on our native path. They do not work as a drop-in face for Nuance Live.**

Nuance Labs streams a finished persona video (their licensed characters). There is no public blendshape / Live Link feed to drive an Epic MetaHuman from a Nuance session.

To use MetaHumans, set `AVATAR_PROVIDER=native` and `render_target=metahuman` (or `both`), then push **ARKit-52** facial weights into Unreal via **Live Link**.

## Why MetaHuman fits the native pipeline

Epic MetaHuman faces are built around the same **ARKit-52** curve set used by Apple ARKit and most realtime lip-sync stacks. Industry pattern:

1. TTS (or audio) → neural lip-sync → 52 float weights @ ~30–60 fps  
2. Stream weights to Unreal as a Live Link subject  
3. MetaHuman `Face_AnimBP` uses a **Live Link Pose** node with Subject Name = your session/character id  

Examples of this pattern (inspiration, not dependencies): Estuary UE SDK, Convai MetaHuman plugin, NPSync, custom Live Link UDP/CBOR harnesses.

## Where it sits in this repo

```
native provider
  → STT / LLM / TTS          (to wire)
  → lip-sync / visemes       (to wire)
  → providers.FaceDriver
       └── metahuman.LiveLinkSink   (UDP stub today)
            └── Unreal MetaHuman Face_AnimBP
```

`internal/providers/metahuman` documents the ARKit-52 name list and a placeholder UDP encoder. Replace the JSON line framing with a real Live Link packet format before production.

## Unreal side checklist (UE 5.6+)

1. Enable **Live Link** (+ MetaHuman plugins).  
2. Author / import MetaHuman **in-editor** (standalone web Creator is sunset).  
3. Open the character’s **Face_AnimBP**.  
4. Feed output through **Live Link Pose**; set Subject Name to the trainer `session_id` (or a stable character id).  
5. Optional: Pixel Streaming / local PIE for QA; body anim can stay idle or use a separate body Live Link later.

## What MetaHuman is *not*

- Not a Nuance `persona_id`.  
- Not a web `<video>` replacement by itself — you need Unreal (or a streamed UE viewport) in the loop.  
- Not a free pass for likeness: Mesh-to-MetaHuman / scans still need rights and consent.

## Product recommendation

| Surface | Provider | Face |
|---------|----------|------|
| Marketing / web demo | `nuance` | Mira (stock) |
| Unreal / game / kiosk / branded human | `native` | MetaHuman + your voice |
| Hybrid | Train once in Go; deploy both providers from the same persona curriculum | |

Keep **one curriculum schema** (`internal/training`) so the same coach facts/style drive Nuance prompts *and* your native LLM system message.
