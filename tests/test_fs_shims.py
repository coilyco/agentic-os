"""Tests for the rm, find and mv fs guard stubs.

The guard refuses a destructive call whose path sits outside the session shadow
and the scratchpad. The shadow root comes from AOS_NATIVE_SESSION_PROJECTS, so
each case builds its own. See COI-2724.
"""

from __future__ import annotations

import os
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parent.parent
INSTALL = ROOT / "scripts" / "fs-shims" / "install.sh"


@pytest.fixture()
def world(tmp_path: Path):
    """A shadow with a projects dir, a decoy outside it, and the installed stubs."""
    shadow = tmp_path / "private" / "tmp" / "u1" / "sess"
    (shadow / "projects").mkdir(parents=True)
    outside = tmp_path / "private" / "tmp" / "elsewhere"
    outside.mkdir(parents=True)
    shims = tmp_path / "shims"
    subprocess.run(["sh", str(INSTALL), str(shims)], check=True, capture_output=True)
    env = {
        **os.environ,
        "AOS_NATIVE_SESSION_PROJECTS": str(shadow / "projects"),
        "PATH": f"{shims}{os.pathsep}/usr/bin:/bin",
    }

    def run(*argv: str, cwd: Path = shadow, extra: dict[str, str] | None = None):
        return subprocess.run(
            [str(shims / argv[0]), *argv[1:]], cwd=cwd, env={**env, **(extra or {})},
            capture_output=True, text=True,
        )

    return shadow, outside, run


def test_rm_inside_the_shadow_runs(world) -> None:
    shadow, _, run = world
    victim = shadow / "projects" / "tree"
    (victim / "sub").mkdir(parents=True)
    assert run("rm", "-rf", str(victim)).returncode == 0
    assert not victim.exists()


def test_rm_outside_the_shadow_is_refused_and_leaves_the_decoy(world) -> None:
    shadow, outside, run = world
    decoy = outside / "decoy"
    decoy.mkdir()
    result = run("rm", "-rf", str(decoy))
    assert result.returncode == 2
    assert "outside the session shadow" in result.stderr
    assert "PATH shim" in result.stderr and "not a floor" in result.stderr
    assert decoy.exists()


def test_rm_relative_escape_is_refused(world) -> None:
    shadow, outside, run = world
    decoy = outside / "decoy"
    decoy.mkdir()
    rel = os.path.relpath(decoy, shadow / "projects")
    assert run("rm", "-rf", rel, cwd=shadow / "projects").returncode == 2
    assert decoy.exists()


def test_rm_through_a_symlink_parent_is_refused(world) -> None:
    shadow, outside, run = world
    (outside / "real").mkdir()
    (shadow / "projects" / "link").symlink_to(outside)
    assert run("rm", "-rf", str(shadow / "projects" / "link" / "real")).returncode == 2
    assert (outside / "real").exists()


def test_rm_of_a_symlink_inside_the_shadow_removes_the_link_only(world) -> None:
    shadow, outside, run = world
    link = shadow / "projects" / "link"
    link.symlink_to(outside)
    assert run("rm", str(link)).returncode == 0
    assert not link.is_symlink() and outside.exists()


def test_double_dash_hides_no_operand(world) -> None:
    _, outside, run = world
    decoy = outside / "-rf"
    decoy.write_text("x")
    assert run("rm", "--", str(decoy)).returncode == 2
    assert decoy.exists()


def test_find_delete_outside_is_refused_and_read_only_find_passes(world) -> None:
    _, outside, run = world
    (outside / "a.tmp").write_text("x")
    assert run("find", str(outside), "-name", "*.tmp", "-delete").returncode == 2
    assert (outside / "a.tmp").exists()
    listing = run("find", str(outside), "-name", "*.tmp")
    assert listing.returncode == 0 and "a.tmp" in listing.stdout


def test_find_exec_outside_is_refused(world) -> None:
    _, outside, run = world
    (outside / "a.tmp").write_text("x")
    assert run("find", str(outside), "-exec", "rm", "{}", ";").returncode == 2
    assert (outside / "a.tmp").exists()


def test_mv_needs_both_ends_inside(world) -> None:
    shadow, outside, run = world
    src = shadow / "projects" / "a"
    src.write_text("x")
    assert run("mv", str(src), str(outside / "a")).returncode == 2
    assert src.exists()
    assert run("mv", str(src), str(shadow / "projects" / "b")).returncode == 0
    (outside / "keep").write_text("x")
    assert run("mv", "-t", str(shadow / "projects"), str(outside / "keep")).returncode == 2


def test_with_no_roots_named_the_guard_is_inert(world, tmp_path: Path) -> None:
    shadow, _, _ = world
    victim = shadow / "projects" / "v"
    victim.mkdir()
    shims = tmp_path / "shims"
    env = {k: v for k, v in os.environ.items()
           if k not in ("AOS_NATIVE_SESSION_PROJECTS", "AOS_FS_GUARD_ROOTS")}
    env["PATH"] = f"{shims}{os.pathsep}/usr/bin:/bin"
    result = subprocess.run([str(shims / "rm"), "-rf", str(victim)], env=env,
                            capture_output=True, text=True)
    assert result.returncode == 0 and not victim.exists()


def test_named_roots_bind_outside_a_native_shadow(world, tmp_path: Path) -> None:
    shadow, outside, _ = world
    shims = tmp_path / "shims"
    inside_dir = shadow / "projects" / "ws"
    inside_dir.mkdir()
    decoy = outside / "decoy"
    decoy.mkdir()
    env = {k: v for k, v in os.environ.items() if k != "AOS_NATIVE_SESSION_PROJECTS"}
    env["PATH"] = f"{shims}{os.pathsep}/usr/bin:/bin"
    env["AOS_FS_GUARD_ROOTS"] = str(inside_dir)
    refused = subprocess.run([str(shims / "rm"), "-rf", str(decoy)], env=env,
                             capture_output=True, text=True)
    assert refused.returncode == 2 and decoy.exists()
    allowed = subprocess.run([str(shims / "rm"), "-rf", str(inside_dir)], env=env,
                             capture_output=True, text=True)
    assert allowed.returncode == 0 and not inside_dir.exists()


def test_rm_still_runs_when_the_caller_passes_no_path(world, tmp_path: Path) -> None:
    shadow, _, _ = world
    shims = tmp_path / "shims"
    victim = shadow / "projects" / "nopath"
    victim.mkdir()
    env = {k: v for k, v in os.environ.items() if k != "PATH"}
    env["AOS_NATIVE_SESSION_PROJECTS"] = str(shadow / "projects")
    result = subprocess.run([str(shims / "rm"), "-rf", str(victim)], env=env,
                            capture_output=True, text=True)
    assert result.returncode == 0 and not victim.exists(), result.stderr


@pytest.fixture()
def shell(world, tmp_path: Path):
    """Run a shell line whose only real rm is a recorder, so no test can delete anything.

    Returns the exit status, stderr and the arguments each rm that got past the
    guard was called with. The stub stands where the system rm would, after the shims.
    """
    shadow, _, _ = world
    shims = tmp_path / "shims"
    recorder = tmp_path / "recorder"
    recorder.mkdir()
    log = tmp_path / "reached.log"
    stub = recorder / "rm"
    stub.write_text(f'#!/bin/sh\necho "$*" >> {log}\n')
    stub.chmod(0o755)

    def run(line: str, cwd: Path = shadow):
        env = {**os.environ, "AOS_NATIVE_SESSION_PROJECTS": str(shadow / "projects"),
               "PATH": f"{shims}{os.pathsep}{recorder}{os.pathsep}/usr/bin:/bin"}
        done = subprocess.run(["/bin/sh", "-c", line], cwd=cwd, env=env,
                              capture_output=True, text=True)
        reached = log.read_text().splitlines() if log.exists() else []
        return done.returncode, done.stderr, reached

    return run


# COI-5506: the reported call, as a seat typed it. A redirect hides the refusal text
# and never changes the operands, so rm sees the same path and must refuse the same way.
@pytest.mark.parametrize("operand", [
    "/.agent-compose", "/x", "//x", "/./x", "/x/", "/x/.", "/x/../y",
])
def test_rm_of_a_path_directly_under_root_is_refused_with_its_redirect(shell, operand) -> None:
    status, _, reached = shell(f"rm -rf {operand} 2>/dev/null")
    assert status == 2 and reached == []


def test_rm_of_a_name_under_root_is_refused_from_the_root_directory(shell) -> None:
    status, err, reached = shell("rm -rf .agent-compose", cwd=Path("/"))
    assert status == 2 and reached == [] and "outside the session shadow" in err


def test_rm_is_refused_in_every_position_of_a_compound_line(shell) -> None:
    for line in (
        "true && rm -rf /x 2>/dev/null",
        "false || rm -rf /x 2>/dev/null; true",
        "echo a; rm -rf /x 2>/dev/null; ls -d /x",
        "(rm -rf /x) 2>/dev/null",
        "for m in a b; do rm -rf /x 2>/dev/null; done",
        "rm -rf /x 2>/dev/null\nls /x\n",
        "echo $(rm -rf /x 2>/dev/null)",
    ):
        status, _, reached = shell(line)
        assert reached == [], line
        assert status in (0, 2), line  # the line's own exit, not rm's


def test_rm_inside_a_loop_runs_while_the_last_rm_outside_is_refused(world, shell) -> None:
    shadow, _, _ = world
    inside = shadow / "projects" / "cwd"
    line = (f"for m in a b; do rm -rf {inside} && mkdir -p {inside}; done; "
            "rm -rf /.agent-compose 2>/dev/null; ls -d /.agent-compose 2>&1 | tail -1")
    _, _, reached = shell(line)
    assert reached == [f"-rf {inside}"] * 2


@pytest.mark.parametrize("line", [
    'rm -rf "$UNSET/x"', 'rm -rf "${UNSET}/"', 'rm -rf $UNSET/x', 'rm -rf -- "$UNSET"/x',
])
def test_an_unset_variable_that_turns_the_operand_into_root_is_refused(shell, line) -> None:
    status, _, reached = shell(f"unset UNSET; {line}")
    assert status == 2 and reached == []


# macOS mktemp ignores TMPDIR for the bare and -t forms, so the stub
# exists there only. GNU mktemp honours TMPDIR and gets no stub.
darwin_only = pytest.mark.skipif(sys.platform != "darwin", reason="the mktemp stub is macOS only")


@darwin_only
@pytest.mark.parametrize("flags", [[], ["-d"], ["-t", "probe"], ["-d", "-t", "probe"]])
def test_mktemp_stays_in_tmpdir_so_its_cleanup_is_allowed(world, flags) -> None:
    shadow, _, run = world
    tmp = shadow / "tmp"
    tmp.mkdir()
    made = run("mktemp", *flags, extra={"TMPDIR": str(tmp)})
    assert made.returncode == 0, made.stderr
    path = Path(made.stdout.strip())
    assert path.parent.resolve() == tmp.resolve() and path.exists()
    assert run("rm", "-rf", str(path)).returncode == 0
    assert not path.exists()


@darwin_only
def test_mktemp_leaves_a_template_and_an_explicit_dir_alone(world) -> None:
    shadow, outside, run = world
    tmp = shadow / "tmp"
    tmp.mkdir()
    named = run("mktemp", "-u", str(outside / "x.XXXXXX"), extra={"TMPDIR": str(tmp)})
    assert named.returncode == 0 and Path(named.stdout.strip()).parent == outside
    chosen = run("mktemp", "-u", "-p", str(outside), extra={"TMPDIR": str(tmp)})
    assert chosen.returncode == 0 and Path(chosen.stdout.strip()).parent.resolve() == outside.resolve()


@darwin_only
def test_mktemp_does_not_follow_a_tmpdir_outside_the_roots(world) -> None:
    _, outside, run = world
    result = run("mktemp", "-u", extra={"TMPDIR": str(outside)})
    assert result.returncode == 0
    assert Path(result.stdout.strip()).parent.resolve() != outside.resolve()


@pytest.mark.parametrize("flag", ["-L", "-H", "-P", "-O2"])
def test_find_leading_options_do_not_hide_the_start_point(world, flag) -> None:
    shadow, outside, run = world
    decoy = outside / "decoy"
    decoy.mkdir()
    assert run("find", flag, str(decoy), "-delete", cwd=shadow / "projects").returncode == 2
    assert decoy.exists()


def test_find_files0_from_is_refused_when_it_writes(world, tmp_path: Path) -> None:
    shadow, outside, run = world
    decoy = outside / "decoy"
    decoy.mkdir()
    starts = shadow / "projects" / "starts"
    starts.write_bytes(os.fsencode(decoy) + b"\0")
    assert run("find", "-files0-from", str(starts), "-delete", cwd=shadow / "projects").returncode == 2
    assert decoy.exists()


def test_find_fprint_outside_is_refused(world) -> None:
    shadow, outside, run = world
    target = outside / "report"
    assert run("find", ".", "-fprint", str(target), cwd=shadow / "projects").returncode == 2
    assert not target.exists()


@pytest.mark.parametrize("spelling", ["-t{}", "-vt{}", "--target={}", "--target-dir={}"])
def test_mv_attached_target_spellings_are_checked(world, spelling) -> None:
    shadow, outside, run = world
    source = shadow / "projects" / "file"
    source.write_text("x")
    assert run("mv", spelling.format(outside), str(source)).returncode == 2
    assert source.exists()


def test_mv_suffix_value_is_not_read_as_a_path(world) -> None:
    shadow, _, run = world
    (shadow / "projects" / "a").write_text("x")
    result = run("mv", "-S", "/bak", "a", "b", cwd=shadow / "projects")
    assert result.returncode == 0, result.stderr


@pytest.mark.parametrize("operand", ["link/../victim", "{}/link/../victim", "link/..", "link/../"])
def test_dotdot_after_a_symlink_is_judged_where_the_kernel_goes(world, operand) -> None:
    shadow, outside, run = world
    projects = shadow / "projects"
    (outside / "sub").mkdir()
    (outside / "victim").write_text("x")
    (projects / "link").symlink_to(outside / "sub")
    assert run("rm", "-rf", operand.format(projects), cwd=projects).returncode == 2
    assert (outside / "victim").exists()


def test_the_env_file_drops_a_find_function_and_fronts_the_guards(tmp_path: Path) -> None:
    """Claude Code defines `find` as a shell function, which outranks PATH."""
    shims = tmp_path / "shims"
    subprocess.run(["sh", str(INSTALL), str(shims)], check=True, capture_output=True)
    script = f'find() {{ echo function; }}; PATH=/usr/bin:/bin; . "{shims}/claude-env.sh"; command -v find git'
    out = subprocess.run(["bash", "-c", script], capture_output=True, text=True, check=True)
    assert out.stdout.split() == [str(shims / "find"), str(shims / "git")]


def test_a_skipped_tool_keeps_the_binary_already_installed(tmp_path: Path) -> None:
    shims = tmp_path / "shims"
    shims.mkdir()
    (shims / "rm").write_text("built guard binary")
    env = {**os.environ, "AOS_SHIM_SKIP": "rm git"}
    subprocess.run(["sh", str(INSTALL), str(shims)], check=True, capture_output=True, env=env)
    assert (shims / "rm").read_text() == "built guard binary"
    assert not (shims / "git").exists()
    assert "fs_guard.py" in (shims / "mv").read_text()


@pytest.fixture()
def granting(world, tmp_path: Path):
    """A config granting one role a write on app.cfg and a delete on app.cfg.tmp."""
    shadow, outside, run = world
    live, spare = outside / "app.cfg", outside / "app.cfg.tmp"
    for path in (live, spare, outside / "other.cfg", shadow / "projects" / "new"):
        path.write_text(path.name)
    config = tmp_path / "home" / ".config" / "agentic-os" / "fs-guard.txt"
    config.parent.mkdir(parents=True)
    later = "2999-01-01T00:00Z"
    config.write_text(f"# comment\nwrite builder {later} {live}\ndelete builder {later} {spare}\n")

    def call(line: str, role: str = "builder"):
        words = line.format(out=outside, new=shadow / "projects" / "new").split()
        extra = {"HOME": str(tmp_path / "home"), "AGENT_GIT_ATTRIBUTION_ROLE": role}
        return run(*words, extra=extra)

    return outside, call


@pytest.mark.parametrize("line", [
    "mv {new} {out}/app.cfg",
    "mv -f -- {new} {out}/app.cfg",
    "rm {out}/app.cfg.tmp",
    "rm -f {out}/app.cfg.tmp",
    "mv {out}/app.cfg.tmp {out}/app.cfg",
])
def test_a_role_grant_admits_its_exact_file_and_use(granting, line) -> None:
    _, call = granting
    result = call(line)
    assert result.returncode == 0, result.stderr


@pytest.mark.parametrize("line", [
    "mv {new} {out}/other.cfg",
    "mv {new} {out}/app.cfg.tmp",
    "mv {new} {out}/app.cfg.bak",
    "mv {out}/app.cfg {new}.moved",
    "mv {out}/other.cfg {out}/app.cfg",
    "mv --backup {new} {out}/app.cfg",
    "mv {new} {out}/other.cfg {out}/app.cfg",
    "mv -t {out} {new}",
    "rm {out}/app.cfg",
    "rm {out}/other.cfg",
    "rm {out}/app.cfg.tmp {out}/other.cfg",
    "rm -rf {out}/app.cfg.tmp",
    "find {out}/app.cfg.tmp -delete",
])
def test_a_role_grant_admits_nothing_beside_its_file_and_use(granting, line) -> None:
    outside, call = granting
    before = sorted((p.name, p.read_text()) for p in outside.iterdir())
    assert call(line).returncode == 2
    assert sorted((p.name, p.read_text()) for p in outside.iterdir()) == before


@pytest.mark.parametrize("role", ["", "other-role"])
def test_a_grant_belongs_to_its_role_alone(granting, role) -> None:
    outside, call = granting
    assert call("rm {out}/app.cfg.tmp", role).returncode == 2
    assert (outside / "app.cfg.tmp").exists()


@pytest.mark.parametrize("kind", ["directory", "symlink"])
def test_a_grant_moves_only_a_regular_file(world, granting, kind) -> None:
    shadow, outside, _ = world
    _, call = granting
    source = shadow / "projects" / "new"
    source.unlink()
    source.mkdir() if kind == "directory" else source.symlink_to(outside / "other.cfg")
    assert call("mv {new} {out}/app.cfg").returncode == 2
    assert (outside / "app.cfg").read_text() == "app.cfg"


def test_a_granted_name_that_became_a_directory_is_refused(granting) -> None:
    outside, call = granting
    (outside / "app.cfg.tmp").unlink()
    (outside / "app.cfg.tmp").mkdir()
    assert call("rm -f {out}/app.cfg.tmp").returncode == 2
    assert (outside / "app.cfg.tmp").is_dir()


@pytest.mark.parametrize("until", ["2000-01-01T00:00Z", "soon", ""])
def test_a_grant_without_a_future_end_admits_nothing(granting, tmp_path: Path, until) -> None:
    outside, call = granting
    config = tmp_path / "home" / ".config" / "agentic-os" / "fs-guard.txt"
    config.write_text(f"delete builder {until} {outside / 'app.cfg.tmp'}\n")
    assert call("rm {out}/app.cfg.tmp").returncode == 2
    assert (outside / "app.cfg.tmp").exists()
