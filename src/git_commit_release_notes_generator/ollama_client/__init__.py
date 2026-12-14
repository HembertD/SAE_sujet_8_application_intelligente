"""Module ollama_client pour l'interaction avec les fournisseurs LLM (Ollama, OpenAI, Anthropic)."""
from git_commit_release_notes_generator.ollama_client.base import LLMProvider
from git_commit_release_notes_generator.ollama_client.llm import (
    PingResult,
    check_llm_reachable,
    check_ollama_reachable,
    generate_commit_message,
    list_llm_models,
    list_ollama_models,
    ping_ollama,
)
from git_commit_release_notes_generator.ollama_client.providers import (
    AnthropicProvider,
    OllamaProvider,
    OpenAICompatibleProvider,
    OpenAIProvider,
    get_provider,
)

__all__ = [
    "LLMProvider",
    "OllamaProvider",
    "OpenAICompatibleProvider",
    "OpenAIProvider",
    "AnthropicProvider",
    "get_provider",
    "PingResult",
    "check_ollama_reachable",
    "check_llm_reachable",
    "list_ollama_models",
    "list_llm_models",
    "ping_ollama",
    "generate_commit_message",
]
