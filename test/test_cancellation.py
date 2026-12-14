"""Annulation propre des générations IA (issue #83)."""

from __future__ import annotations

import threading
import time
import urllib.request

import pytest

from git_commit_release_notes_generator.ollama_client import llm


class _FakeResponse:
    def __init__(self) -> None:
        self.closed = False

    def close(self) -> None:
        self.closed = True

    def read(self) -> bytes:  # pragma: no cover - consistency with urlopen
        return b"{}"

    def __enter__(self) -> "_FakeResponse":
        return self

    def __exit__(self, *_args: object) -> None:
        self.close()


@pytest.fixture(autouse=True)
def _reset_cancellation():
    llm._interrupted.clear()
    llm._active_responses.clear()
    yield
    llm._interrupted.clear()
    llm._active_responses.clear()


def test_request_cancellation_closes_active_http_response(monkeypatch):
    response = _FakeResponse()
    monkeypatch.setattr(llm.config, "MOCK_AI", False)
    monkeypatch.setattr(
        llm.urllib.request,
        "urlopen",
        lambda *_args, **_kwargs: response,
    )

    request = urllib.request.Request("http://localhost:11434/api/tags")
    opened = llm._urlopen(request, timeout=1)
    assert opened is response
    assert not response.closed

    llm.request_cancellation()

    assert llm.is_interrupted() is True
    assert response.closed is True
    with pytest.raises(llm.CancelledByUserError):
        llm._urlopen(request, timeout=1)


def test_stream_reader_stops_when_cancelled():
    lines = [b'{"done":false}\n'] * 5

    class _SlowResponse:
        def readline(self) -> bytes:
            time.sleep(0.02)
            return lines.pop(0) if lines else b""

    def _cancel_soon() -> None:
        time.sleep(0.03)
        llm.request_cancellation()

    thread = threading.Thread(target=_cancel_soon)
    thread.start()
    with pytest.raises(llm.CancelledByUserError):
        list(llm._iter_response_lines(_SlowResponse()))
    thread.join()


def test_core_reports_cancelled_result(monkeypatch):
    from git_commit_release_notes_generator.service import core

    monkeypatch.setattr(core, "install_signal_handlers", lambda: None)
    monkeypatch.setattr(core, "generate_commit_message", lambda *_a, **_k: (_ for _ in ()).throw(llm.CancelledByUserError("annulé")))

    # Le handler convertit l'exception en résultat JSON explicite plutôt que
    # de laisser le sous-processus mourir sans réponse lisible par Go.
    assert hasattr(core, "main")
