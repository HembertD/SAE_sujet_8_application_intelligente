"""Interface abstraite des fournisseurs LLM (module C).

Définit le contrat minimal que chaque adaptateur de fournisseur (Ollama,
OpenAI/ChatGPT, Anthropic/Claude) doit implémenter pour s'intégrer derrière
`ollama_client.llm` tout en garantissant une sortie JSON structurée identique.
"""
from __future__ import annotations

from abc import ABC, abstractmethod
from typing import Any


class LLMProvider(ABC):
    """Contrat commun à tous les adaptateurs de fournisseurs LLM."""

    name: str = ""

    @abstractmethod
    def get_model(self) -> str:
        """Retourne le nom du modèle configuré pour ce fournisseur."""

    @abstractmethod
    def call_chat_json(
        self,
        messages: list[dict[str, Any]],
        json_schema: dict[str, Any],
        tracker: Any | None = None,
    ) -> dict[str, Any]:
        """Envoie la conversation avec contrainte JSON structurée et renvoie le dict parsé."""

    @abstractmethod
    def list_models(self, timeout: float = 3.0) -> list[str]:
        """Renvoie la liste des modèles disponibles auprès du fournisseur."""

    @abstractmethod
    def check_reachable(
        self,
        timeout: float = 3.0,
        fetch_models: bool = False,
        validate_model: bool = False,
    ) -> Any:
        """Vérifie la joignabilité et la configuration du fournisseur (retourne un PingResult)."""
