# Rust GPUI comparison

This program draws the same screen as `cmd/demo/cards` with Rust GPUI. It is a measuring tool only: GoGPUI does not use it, and nothing here ships with an application.

Build it with a current Rust toolchain, from this folder:

```sh
cargo build --release --locked
```

`bench/measure.py` runs it when the binary exists.
