//! A C ABI for libperfusion, mirroring libinjection's `libinjection_sqli`
//! and `libinjection_xss` so that the Go side can treat both alike.
//!
//! Built for WebAssembly it needs neither `std` nor an allocator, so the
//! module has no imports at all. Built natively, for cgo, it links `std`
//! for its panic handling.

#![cfg_attr(target_family = "wasm", no_std)]

use core::slice;

/// The size of the buffer `libperfusion_sqli` writes a fingerprint to: the
/// same as libinjection's, though a fingerprint here is at most 5 bytes and
/// a NUL.
pub const FINGERPRINT_SIZE: usize = 8;

/// Checks `len` bytes at `s` for SQL injection. Returns 1 and writes the
/// NUL-terminated fingerprint to `fp` if it is one, and otherwise returns 0
/// and writes an empty string.
///
/// # Safety
///
/// `s` must be valid for reads of `len` bytes and `fp` for writes of
/// `FINGERPRINT_SIZE` bytes.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn libperfusion_sqli(s: *const u8, len: usize, fp: *mut u8) -> i32 {
    let input = unsafe { slice::from_raw_parts(s, len) };
    let out = unsafe { slice::from_raw_parts_mut(fp, FINGERPRINT_SIZE) };
    match libperfusion::sqli(input) {
        Some(fingerprint) => {
            let bytes = fingerprint.as_bytes();
            let n = bytes.len().min(FINGERPRINT_SIZE - 1);
            out[..n].copy_from_slice(&bytes[..n]);
            out[n] = 0;
            1
        }
        None => {
            out[0] = 0;
            0
        }
    }
}

/// Checks `len` bytes at `s` for cross-site scripting. Returns 1 if it is,
/// and 0 otherwise.
///
/// # Safety
///
/// `s` must be valid for reads of `len` bytes.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn libperfusion_xss(s: *const u8, len: usize) -> i32 {
    let input = unsafe { slice::from_raw_parts(s, len) };
    i32::from(libperfusion::xss(input))
}

#[cfg(target_family = "wasm")]
#[panic_handler]
fn panic(_: &core::panic::PanicInfo) -> ! {
    core::arch::wasm32::unreachable()
}
