use std::process::Command;

fn main() {
    println!("cargo::rerun-if-changed=database/migrations");
    println!("cargo::rerun-if-changed=database/schema");

    // The image workflows pass these as build args; a local build reads the commit from git.
    println!("cargo::rerun-if-env-changed=TRADEHALL_COMMIT");
    println!("cargo::rerun-if-env-changed=TRADEHALL_BUILD");

    let commit = std::env::var("TRADEHALL_COMMIT")
        .ok()
        .filter(|commit| !commit.is_empty())
        .or_else(git_commit)
        .unwrap_or_default();
    let build = std::env::var("TRADEHALL_BUILD").unwrap_or_default();

    println!("cargo::rustc-env=TRADEHALL_COMMIT={}", &commit[..commit.len().min(12)]);
    println!("cargo::rustc-env=TRADEHALL_BUILD={build}");
}

fn git_commit() -> Option<String> {
    let output = Command::new("git").args(["rev-parse", "HEAD"]).output().ok()?;

    output
        .status
        .success()
        .then(|| String::from_utf8_lossy(&output.stdout).trim().to_owned())
}
