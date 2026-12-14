# Builds the libperfusion C ABI crate to WebAssembly and translates it to Go.
# The build context is the repository root.

FROM rust:1-alpine AS wasm

RUN apk add --no-cache binaryen && rustup target add wasm32-unknown-unknown

ADD buildtools/libperfusion /libperfusion
WORKDIR /libperfusion
# rustc reserves 1 MB of stack by default, which every instance of the module
# then carries. libperfusion does not recurse and keeps little on the stack.
ENV RUSTFLAGS="-C link-arg=-zstack-size=65536"
RUN cargo build --release --locked --target wasm32-unknown-unknown

RUN wasm-opt -o /libperfusion.wasm --flatten --rereloop --converge -O3 target/wasm32-unknown-unknown/release/perfusion.wasm

FROM golang:1.27-trixie

COPY --from=wasm /libperfusion.wasm /build/
WORKDIR /build
RUN go run github.com/ncruces/wasm2go@v0.4.20 -unsafe -pkg=wasm2go < libperfusion.wasm > libperfusion.wasm.go

CMD ["cp", "/build/libperfusion.wasm.go", "/out/"]
