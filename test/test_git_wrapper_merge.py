"""Tests du contexte de merge exposé par GitWrapper.

Les scénarios créent de vrais dépôts Git temporaires : ils vérifient les
stages d'index, les marqueurs de conflit et le payload envoyé au LLM, sans
réseau ni fixture externe.
"""
import contextlib
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "src"))

from git_commit_release_notes_generator.service.git_wrapper import GitWrapper, GitWrapperError


class GitWrapperMergeTests(unittest.TestCase):
    def setUp(self) -> None:
        self._wrappers: list[GitWrapper] = []

    def _wrapper(self, repo: Path) -> GitWrapper:
        wrapper = GitWrapper(repo)
        self._wrappers.append(wrapper)
        return wrapper

    @contextlib.contextmanager
    def _tempdir(self):
        """TemporaryDirectory qui ferme d'abord les dépôts GitPython ouverts.

        GitPython garde des processus `git cat-file` lancés depuis le dépôt :
        sous Windows, ils verrouillent le dossier et sa suppression échoue
        (WinError 32, "fichier utilisé par un autre processus").
        """
        # Ne fermer que les dépôts créés dans ce bloc : un _tempdir() imbriqué
        # ne doit pas fermer les dépôts du bloc extérieur (verrou Windows).
        start = len(self._wrappers)
        with tempfile.TemporaryDirectory() as tmp:
            try:
                yield tmp
            finally:
                for wrapper in self._wrappers[start:]:
                    wrapper.repo.close()
                del self._wrappers[start:]

    def _git(self, repo: Path, *args: str, check: bool = True) -> subprocess.CompletedProcess:
        return subprocess.run(
            ["git", *args],
            cwd=repo,
            check=check,
            text=True,
            capture_output=True,
        )

    def _init_repo(self, repo: Path) -> None:
        self._git(repo, "init", "-b", "main")
        self._git(repo, "config", "user.email", "test@example.com")
        self._git(repo, "config", "user.name", "Test User")
        self._git(repo, "config", "commit.gpgsign", "false")
        self._git(repo, "config", "tag.gpgsign", "false")

    def _write_and_commit(self, repo: Path, path: str, content: str, message: str) -> None:
        file_path = repo / path
        file_path.parent.mkdir(parents=True, exist_ok=True)
        file_path.write_text(content, encoding="utf-8")
        self._git(repo, "add", path)
        self._git(repo, "commit", "-m", message)

    def _write_binary_and_commit(self, repo: Path, path: str, content: bytes, message: str) -> None:
        file_path = repo / path
        file_path.parent.mkdir(parents=True, exist_ok=True)
        file_path.write_bytes(content)
        self._git(repo, "add", path)
        self._git(repo, "commit", "-m", message)

    def _diverged_file(self, repo: Path, ours: str = "main\n", theirs: str = "feature\n") -> GitWrapper:
        self._write_and_commit(repo, "f.txt", "base\n", "base")
        self._git(repo, "checkout", "-b", "feature")
        self._write_and_commit(repo, "f.txt", theirs, "feature change")
        self._git(repo, "checkout", "main")
        self._write_and_commit(repo, "f.txt", ours, "main change")
        return self._wrapper(repo)

    def test_merge_conflict_payload_contains_state_and_sections(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            wrapper = self._diverged_file(repo)

            result = self._git(repo, "merge", "feature", check=False)
            self.assertNotEqual(result.returncode, 0)

            state = wrapper.get_git_state()
            self.assertEqual(state.branch, "main")
            self.assertEqual(state.operation, "merge")
            self.assertTrue(state.in_progress)
            self.assertTrue(state.has_conflicts)
            self.assertFalse(state.is_merge_commit)
            self.assertTrue(state.merge_head)
            self.assertTrue(state.merge_base)
            self.assertEqual(len(state.merge_heads), 1)

            self.assertEqual(wrapper.get_unmerged_paths(), ["f.txt"])
            self.assertEqual(wrapper.get_staged_diff(), [])
            self.assertEqual(wrapper.get_staged_file_names(), [])

            conflicts = wrapper.get_conflict_files()
            self.assertEqual(len(conflicts), 1)
            conflict = conflicts[0]
            self.assertEqual(conflict.path, "f.txt")
            self.assertEqual(conflict.conflict_type, "both_modified")
            self.assertFalse(conflict.is_binary)
            self.assertTrue(conflict.resolution_supported)
            self.assertFalse(conflict.truncated)
            self.assertEqual(conflict.base_content, "base\n")
            self.assertEqual(conflict.ours_content, "main\n")
            self.assertEqual(conflict.theirs_content, "feature\n")
            self.assertEqual(len(conflict.sections), 1)

            section = conflict.sections[0]
            self.assertEqual(section.file_path, "f.txt")
            self.assertEqual(section.ours, "main")
            self.assertEqual(section.theirs, "feature")
            self.assertIsNone(section.base)
            self.assertEqual(section.source, "markers")
            self.assertEqual(section.conflict_type, "both_modified")

            sections = wrapper.get_conflict_sections()
            self.assertEqual(len(sections), 1)
            self.assertEqual(sections[0].file_path, "f.txt")

            payload = wrapper.get_llm_payload()
            self.assertEqual(
                set(payload),
                {"repository", "summary", "files", "conflicts"},
            )
            self.assertEqual(payload["repository"]["operation"], "merge")
            self.assertEqual(payload["summary"]["file_count"], 0)
            self.assertEqual(payload["summary"]["conflict_count"], 1)
            self.assertFalse(payload["summary"]["truncated"])
            self.assertEqual(payload["conflicts"][0]["path"], "f.txt")
            self.assertEqual(payload["conflicts"][0]["sections"][0]["ours"], "main")

    def test_diff3_markers_expose_base_section(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._git(repo, "config", "merge.conflictStyle", "diff3")
            wrapper = self._diverged_file(repo)

            result = self._git(repo, "merge", "feature", check=False)
            self.assertNotEqual(result.returncode, 0)

            sections = wrapper.get_conflict_sections()
            self.assertEqual(len(sections), 1)
            self.assertEqual(sections[0].base, "base")
            self.assertEqual(sections[0].ours, "main")
            self.assertEqual(sections[0].theirs, "feature")

    def test_add_add_conflict_has_no_base_content(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._write_and_commit(repo, "README.md", "base\n", "base")

            self._git(repo, "checkout", "-b", "feature")
            self._write_and_commit(repo, "new.txt", "feature\n", "feature add")
            self._git(repo, "checkout", "main")
            self._write_and_commit(repo, "new.txt", "main\n", "main add")

            result = self._git(repo, "merge", "feature", check=False)
            self.assertNotEqual(result.returncode, 0)

            conflicts = self._wrapper(repo).get_conflict_files()
            self.assertEqual(len(conflicts), 1)
            conflict = conflicts[0]
            self.assertEqual(conflict.path, "new.txt")
            self.assertEqual(conflict.conflict_type, "both_added")
            self.assertIsNone(conflict.base_content)
            self.assertEqual(conflict.ours_content, "main\n")
            self.assertEqual(conflict.theirs_content, "feature\n")
            self.assertTrue(conflict.resolution_supported)

    def test_delete_modify_conflict_exposes_missing_side(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._write_and_commit(repo, "del.txt", "base\n", "base")

            self._git(repo, "checkout", "-b", "feature")
            self._write_and_commit(repo, "del.txt", "feature\n", "feature change")
            self._git(repo, "checkout", "main")
            (repo / "del.txt").unlink()
            self._git(repo, "add", "-A")
            self._git(repo, "commit", "-m", "main delete")

            result = self._git(repo, "merge", "feature", check=False)
            self.assertNotEqual(result.returncode, 0)

            conflicts = self._wrapper(repo).get_conflict_files()
            self.assertEqual(len(conflicts), 1)
            conflict = conflicts[0]
            self.assertEqual(conflict.path, "del.txt")
            self.assertEqual(conflict.conflict_type, "deleted_by_us")
            self.assertIsNone(conflict.ours_content)
            self.assertEqual(conflict.theirs_content, "feature\n")
            self.assertFalse(conflict.is_binary)

    def test_binary_conflict_is_metadata_only(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._write_binary_and_commit(repo, "bin.dat", b"\x00base\n", "base")

            self._git(repo, "checkout", "-b", "feature")
            self._write_binary_and_commit(repo, "bin.dat", b"\x00feature\n", "feature")
            self._git(repo, "checkout", "main")
            self._write_binary_and_commit(repo, "bin.dat", b"\x00main\n", "main")

            result = self._git(repo, "merge", "feature", check=False)
            self.assertNotEqual(result.returncode, 0)

            conflicts = self._wrapper(repo).get_conflict_files()
            self.assertEqual(len(conflicts), 1)
            conflict = conflicts[0]
            self.assertEqual(conflict.path, "bin.dat")
            self.assertTrue(conflict.is_binary)
            self.assertFalse(conflict.resolution_supported)
            self.assertEqual(conflict.sections, [])
            self.assertEqual(conflict.reason, "fichier binaire")

    def test_clean_merge_in_progress_exposes_staged_diff(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._write_and_commit(repo, "a.txt", "base\n", "base")

            self._git(repo, "checkout", "-b", "feature")
            self._write_and_commit(repo, "a.txt", "feature\n", "feature change")
            self._git(repo, "checkout", "main")
            self._write_and_commit(repo, "b.txt", "main\n", "main change")

            result = self._git(repo, "merge", "--no-ff", "--no-commit", "feature", check=False)
            self.assertEqual(result.returncode, 0)

            wrapper = self._wrapper(repo)
            state = wrapper.get_git_state()
            self.assertEqual(state.operation, "merge")
            self.assertTrue(state.in_progress)
            self.assertFalse(state.has_conflicts)

            files = wrapper.get_staged_diff()
            self.assertEqual(len(files), 1)
            self.assertEqual(files[0].path, "a.txt")
            self.assertIn("+feature", files[0].patch)

            payload = wrapper.get_merge_payload()
            self.assertEqual(payload["summary"]["file_count"], 1)
            self.assertEqual(payload["summary"]["conflict_count"], 0)
            self.assertEqual(payload["conflicts"], [])

    def test_completed_merge_commit_exposes_two_parents(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._write_and_commit(repo, "a.txt", "base\n", "base")

            self._git(repo, "checkout", "-b", "feature")
            self._write_and_commit(repo, "a.txt", "feature\n", "feature change")
            self._git(repo, "checkout", "main")
            self._write_and_commit(repo, "b.txt", "main\n", "main change")

            result = self._git(repo, "merge", "--no-ff", "feature", "-m", "merge feature", check=False)
            self.assertEqual(result.returncode, 0)

            state = self._wrapper(repo).get_git_state()
            self.assertEqual(state.operation, "none")
            self.assertFalse(state.in_progress)
            self.assertFalse(state.has_conflicts)
            self.assertTrue(state.is_merge_commit)
            self.assertEqual(len(state.head_parents), 2)

    def test_resolved_conflict_is_staged_and_no_longer_conflicting(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            wrapper = self._diverged_file(repo)

            result = self._git(repo, "merge", "feature", check=False)
            self.assertNotEqual(result.returncode, 0)

            (repo / "f.txt").write_text("resolved\n", encoding="utf-8")
            self._git(repo, "add", "f.txt")

            state = wrapper.get_git_state()
            self.assertEqual(state.operation, "merge")
            self.assertTrue(state.in_progress)
            self.assertFalse(state.has_conflicts)
            self.assertEqual(wrapper.get_unmerged_paths(), [])

            files = wrapper.get_staged_diff()
            self.assertEqual(len(files), 1)
            self.assertEqual(files[0].path, "f.txt")
            self.assertIn("+resolved", files[0].patch)

            payload = wrapper.get_merge_payload()
            self.assertEqual(payload["summary"]["conflict_count"], 0)
            self.assertEqual(payload["summary"]["file_count"], 1)

    def test_cherry_pick_conflict_is_detected(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._write_and_commit(repo, "f.txt", "base\n", "base")

            self._git(repo, "checkout", "-b", "feature")
            self._write_and_commit(repo, "f.txt", "feature\n", "feature change")
            self._git(repo, "checkout", "main")
            self._write_and_commit(repo, "f.txt", "main\n", "main change")

            result = self._git(repo, "cherry-pick", "feature", check=False)
            self.assertNotEqual(result.returncode, 0)

            wrapper = self._wrapper(repo)
            state = wrapper.get_git_state()
            self.assertEqual(state.operation, "cherry-pick")
            self.assertTrue(state.in_progress)
            self.assertTrue(state.has_conflicts)
            self.assertEqual(len(wrapper.get_conflict_files()), 1)

    def test_rebase_conflict_is_detected(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._write_and_commit(repo, "f.txt", "base\n", "base")

            self._git(repo, "checkout", "-b", "feature")
            self._write_and_commit(repo, "f.txt", "feature\n", "feature change")
            self._git(repo, "checkout", "main")
            self._write_and_commit(repo, "f.txt", "main\n", "main change")
            self._git(repo, "checkout", "feature")

            result = self._git(repo, "rebase", "main", check=False)
            self.assertNotEqual(result.returncode, 0)

            wrapper = self._wrapper(repo)
            state = wrapper.get_git_state()
            self.assertEqual(state.operation, "rebase")
            self.assertTrue(state.in_progress)
            self.assertTrue(state.has_conflicts)
            self.assertEqual(len(wrapper.get_conflict_files()), 1)

    def test_payload_without_merge_keeps_historical_keys(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._write_and_commit(repo, "f.txt", "base\n", "base")
            (repo / "f.txt").write_text("changed\n", encoding="utf-8")
            self._git(repo, "add", "f.txt")

            wrapper = self._wrapper(repo)
            payload = wrapper.get_llm_payload()

            self.assertEqual(payload["repository"]["operation"], "none")
            self.assertFalse(payload["repository"]["in_progress"])
            self.assertFalse(payload["repository"]["has_conflicts"])
            self.assertEqual(payload["summary"]["file_count"], 1)
            self.assertEqual(payload["summary"]["conflict_count"], 0)
            self.assertEqual(payload["conflicts"], [])
            self.assertEqual(payload["files"][0]["path"], "f.txt")

    def test_large_conflict_is_truncated(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._write_and_commit(repo, "big.txt", "base\n" * 400, "base")

            self._git(repo, "checkout", "-b", "feature")
            self._write_and_commit(repo, "big.txt", "feature\n" * 400, "feature change")
            self._git(repo, "checkout", "main")
            self._write_and_commit(repo, "big.txt", "main\n" * 400, "main change")

            result = self._git(repo, "merge", "feature", check=False)
            self.assertNotEqual(result.returncode, 0)

            wrapper = self._wrapper(repo)
            conflicts = wrapper.get_conflict_files(max_chars=120)
            self.assertEqual(len(conflicts), 1)
            self.assertTrue(conflicts[0].truncated)
            self.assertIn("[TRUNCATED]", conflicts[0].sections[0].ours)

            payload = wrapper.get_merge_payload(max_chars=120, total_max_chars=2000)
            self.assertTrue(payload["summary"]["truncated"])
            self.assertIn("big.txt", payload["summary"]["truncated_files"])
            self.assertLessEqual(len(json.dumps(payload, ensure_ascii=False)), 2000)

    def test_parse_conflict_sections_with_multiple_blocks(self):
        text = """before
<<<<<<< HEAD
ours1
||||||| base
base1
=======
theirs1
>>>>>>> feature
middle
<<<<<<< HEAD
ours2
=======
theirs2
>>>>>>> feature
after
"""

        sections = GitWrapper._parse_conflict_sections("x.py", text, context_lines=1)

        self.assertEqual(len(sections), 2)
        self.assertEqual(sections[0].section_index, 0)
        self.assertEqual(sections[0].start_line, 2)
        self.assertEqual(sections[0].end_line, 8)
        self.assertEqual(sections[0].ours, "ours1")
        self.assertEqual(sections[0].theirs, "theirs1")
        self.assertEqual(sections[0].base, "base1")
        self.assertEqual(sections[0].context_before, "before")
        self.assertEqual(sections[0].context_after, "middle")
        self.assertEqual(sections[1].section_index, 1)
        self.assertEqual(sections[1].start_line, 10)
        self.assertEqual(sections[1].end_line, 14)
        self.assertEqual(sections[1].ours, "ours2")
        self.assertEqual(sections[1].theirs, "theirs2")
        self.assertIsNone(sections[1].base)
        self.assertEqual(sections[1].context_before, "middle")
        self.assertEqual(sections[1].context_after, "after")

    def test_conflict_type_from_stages(self):
        cases = [
            ({1, 2, 3}, "both_modified"),
            ({2, 3}, "both_added"),
            ({1, 2}, "deleted_by_them"),
            ({1, 3}, "deleted_by_us"),
            ({1}, "both_deleted"),
            ({2}, "added_by_us"),
            ({3}, "added_by_them"),
            (set(), "unknown"),
        ]
        for stages, expected in cases:
            with self.subTest(stages=stages):
                self.assertEqual(GitWrapper._conflict_type_from_stages(stages), expected)

    def test_revert_conflict_both_deleted_unknown_and_budget_edge_cases(self):
        with self._tempdir() as tmp:
            repo = Path(tmp)
            self._init_repo(repo)
            self._write_and_commit(repo, "f.txt", "ligne 1\n", "base")
            self._write_and_commit(repo, "f.txt", "ligne 2\n", "second")
            first_sha = self._git(repo, "rev-list", "--max-parents=0", "HEAD").stdout.strip()
            self._write_and_commit(repo, "f.txt", "ligne 3\n", "third")
            # Crée un conflit de revert
            res = self._git(repo, "revert", "--no-commit", first_sha, check=False)
            if res.returncode == 0:
                (repo / ".git" / "REVERT_HEAD").write_text(first_sha, encoding="utf-8")

            wrapper = self._wrapper(repo)
            state = wrapper.get_git_state()
            self.assertEqual(state.operation, "revert")
            self.assertTrue(state.in_progress)

            # _parse_conflict_sections tronqué sans ======= ni >>>>>>>
            incomplete = GitWrapper._parse_conflict_sections("a.txt", "<<<<<<< HEAD\nours\n")
            self.assertEqual(len(incomplete), 1)
            self.assertEqual(GitWrapper._truncate("abc", -5), ("\n... [TRUNCATED] ...", True))
            self.assertTrue(GitWrapper._contains_truncation([{"k": "... [TRUNCATED] ..."}]))
            self.assertFalse(GitWrapper._contains_truncation(42))

            # _read_git_file absent, _get_unmerged_stages en bytes / malformé / erreur
            self.assertEqual(wrapper._read_git_file("FICHIER_INEXISTANT"), "")
            class _FakeLsGit:
                def ls_files(self, *_a, **_k):
                    return b"invalide\x00100644 sha\tshort.py\x00100644 sha X\tbad_stage.py\x00100644 sha 2\tok.py\x00"
            class _FailLsGit:
                def ls_files(self, *_a, **_k):
                    raise RuntimeError("ls fail")

            from unittest.mock import patch as _patch
            with _patch.object(wrapper.repo, "git", _FakeLsGit()):
                self.assertEqual(wrapper._get_unmerged_stages(), {"ok.py": {2: "sha"}})
            with _patch.object(wrapper.repo, "git", _FailLsGit()):
                with self.assertRaises(GitWrapperError):
                    wrapper._get_unmerged_stages()

            # _show_stage OSError et non-UTF8 ; _read_worktree_text sur bare repo
            with _patch("git_commit_release_notes_generator.service.git_wrapper.subprocess.run", side_effect=OSError("no git")):
                with self.assertRaises(GitWrapperError):
                    wrapper._show_stage("f.txt", 2)
            class _BinProc:
                returncode = 0
                stdout = b"\xff\xfe"
            with _patch("git_commit_release_notes_generator.service.git_wrapper.subprocess.run", return_value=_BinProc()):
                self.assertEqual(wrapper._show_stage("f.txt", 2), (None, True))
            with _patch.object(type(wrapper.repo), "working_tree_dir", None):
                self.assertEqual(wrapper._read_worktree_text("f.txt"), (None, False))

            # get_merge_payload quand un fichier indexé classique est tronqué par max_chars
            with self._tempdir() as tmp2:
                repo2 = Path(tmp2)
                self._init_repo(repo2)
                self._write_and_commit(repo2, "staged_big.txt", "a\n", "init big")
                (repo2 / "staged_big.txt").write_text("ligne longue " * 100 + "\n", encoding="utf-8")
                self._git(repo2, "add", "staged_big.txt")
                mp = self._wrapper(repo2).get_merge_payload(max_chars=50, total_max_chars=0)
                self.assertIn("staged_big.txt", mp["summary"]["truncated_files"])

            # get_git_state : merge_base vide/erreur et erreur générale encapsulée
            (repo / ".git" / "MERGE_HEAD").write_text(first_sha + "\n", encoding="utf-8")
            with _patch.object(type(wrapper.repo), "merge_base", return_value=[]):
                st_empty_base = wrapper.get_git_state()
                self.assertEqual(st_empty_base.merge_base, "")
            with _patch.object(type(wrapper.repo), "merge_base", side_effect=RuntimeError("no base")):
                st = wrapper.get_git_state()
                self.assertEqual(st.merge_base, "")
            with _patch.object(wrapper, "_get_unmerged_stages", side_effect=GitWrapperError("gw err")):
                with self.assertRaises(GitWrapperError):
                    wrapper.get_git_state()
                with self.assertRaises(GitWrapperError):
                    wrapper.get_conflict_files()
            with _patch.object(wrapper, "_get_unmerged_stages", side_effect=RuntimeError("boom")):
                with self.assertRaises(GitWrapperError):
                    wrapper.get_git_state()

            # _apply_total_budget quand le budget est déjà impossible à tenir (rupture de boucle)
            tiny_payload = {"files": [{"path": "a.py", "patch": "X" * 10}], "conflicts": [{"path": "c.py", "sections": [{"ours": "Z" * 10}]}]}
            GitWrapper._apply_total_budget(tiny_payload, 5, set())

            # get_conflict_files avec erreur inattendue -> GitWrapperError
            with _patch.object(wrapper, "_show_stage", side_effect=RuntimeError("unexpected")):
                orig_stages_err = wrapper._get_unmerged_stages
                wrapper._get_unmerged_stages = lambda: {"x.py": {2: "a"}}
                with self.assertRaises(GitWrapperError):
                    wrapper.get_conflict_files()
                wrapper._get_unmerged_stages = orig_stages_err

            # _apply_total_budget sur budget <= 0 et réduction des files puis des conflicts
            files_payload = {"files": [{"path": "a.py", "patch": "X" * 1000}], "conflicts": []}
            self.assertIs(GitWrapper._apply_total_budget(files_payload, 0, set()), files_payload)
            trunc_files_set: set[str] = set()
            reduced_files = GitWrapper._apply_total_budget(files_payload, 400, trunc_files_set)
            self.assertIn("a.py", trunc_files_set)
            self.assertLess(len(reduced_files["files"][0]["patch"]), 1000)

            conflicts_payload = {
                "files": [{"path": "small.py", "patch": "X" * 100}],
                "conflicts": [
                    {
                        "path": "c.py",
                        "ours_content": "Y" * 1000,
                        "sections": [{"ours": "Z" * 1000}],
                    }
                ],
            }
            trunc_conflicts_set: set[str] = set()
            reduced_conflicts = GitWrapper._apply_total_budget(conflicts_payload, 700, trunc_conflicts_set)
            self.assertIn("c.py", trunc_conflicts_set)
            self.assertLess(len(reduced_conflicts["conflicts"][0]["ours_content"]), 1000)

            sections_only_payload = {
                "files": [],
                "conflicts": [
                    {
                        "path": "sec.py",
                        "ours_content": "ok",
                        "sections": [{"ours": "Z" * 1000}],
                    }
                ],
            }
            sec_set: set[str] = set()
            reduced_sec = GitWrapper._apply_total_budget(sections_only_payload, 350, sec_set)
            self.assertIn("sec.py", sec_set)
            self.assertLess(len(reduced_sec["conflicts"][0]["sections"][0]["ours"]), 1000)

            # _apply_total_budget : épuisement des 12 itérations et types malformés + summary non-dict
            exhaust_payload = {"files": [{"path": "huge.py", "patch": "X" * 1_000_000}], "conflicts": []}
            GitWrapper._apply_total_budget(exhaust_payload, 50, set())
            malformed = {
                "files": ["not-a-dict"],
                "conflicts": ["not-a-dict", {"path": "x.py", "sections": ["not-a-dict"]}],
            }
            GitWrapper._apply_total_budget(malformed, 10, set())
            GitWrapper._apply_total_budget({"files": "not-list", "conflicts": "not-list"}, 10, set())
            GitWrapper._apply_total_budget(
                {"files": [], "conflicts": [{"path": "x.py", "sections": "not-list"}]},
                10,
                set(),
            )
            with _patch.object(GitWrapper, "_apply_total_budget", return_value={"files": [], "conflicts": []}):
                no_sum = self._wrapper(repo).get_merge_payload()
                self.assertNotIn("summary", no_sum)

            # _show_stage / _read_worktree_text sur binaire / absent / non-UTF8
            (repo / "bad_utf8.txt").write_bytes(b"\xff\xfe\xfd")
            self.assertEqual(wrapper._read_worktree_text("bad_utf8.txt"), (None, True))
            self.assertEqual(wrapper._read_worktree_text("absent.txt"), (None, False))

            # get_conflict_files avec both_deleted et unknown via mock de _get_unmerged_stages
            orig_stages = wrapper._get_unmerged_stages
            wrapper._get_unmerged_stages = lambda: {"del.txt": {1: "abc"}, "unk.txt": {9: "def"}}
            cfs = wrapper.get_conflict_files()
            by_path = {c.path: c for c in cfs}
            self.assertEqual(by_path["del.txt"].reason, "fichier supprimé des deux côtés")
            self.assertEqual(by_path["unk.txt"].reason, "type de conflit non pris en charge")
            wrapper._get_unmerged_stages = orig_stages


if __name__ == "__main__":
    unittest.main()
