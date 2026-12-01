# ZimaOS Blue v0.11.1

Blue sends fewer tool definitions for standalone greetings and replies that explicitly request no tools.

- Standalone greetings and thanks omit tool definitions in regular chat. Agent mode and conversations with active tool discovery keep their existing routing.
- Quoted phrases and code samples such as `without tools` no longer disable tools for a file task. Explicit tool opt-outs still work.
- Image routing recognizes `art` as a whole word, avoiding false matches inside words such as `Start`.

In a local test with the same model and cache disabled, the answer to a standalone greeting used 55.6% fewer tokens than the previous routing patch. Two ezpp profiling questions used 56.4% fewer answer-turn tokens than Blue 0.11.0, with both answers still correct.
