"""Uzun metni sırayı ve kelimeleri koruyarak motorun kaldırabileceği parçalara böler."""

import re

# Chatterbox parça başına en çok 1000 konuşma jetonu (yaklaşık 40 sn) üretir;
# 250 karakter bunun altında kalır.
MAX_CHARS = 250

# Noktalama yalnız ardından boşluk geliyorsa sınırdır: "29.10.2026" ve "3,5" bölünmez.
_SENTENCE = re.compile(r"(?<=[.!?…])\s+")
_CLAUSE = re.compile(r"(?<=[,;:])\s+")
# Almancada sıra sayısı ("29. Oktober") ve kısaltma ("z. B.", "Dr.") noktası cümleyi
# bitirmez. Yıl gibi uzun sayılar kapsam dışıdır: "Es war 2026." cümle sonudur.
_GERMAN_NO_BREAK = re.compile(r"(?<!\S)(?:\d{1,2}|[^\W\d_]|Dr|Prof|Nr|bzw|ca|ggf|inkl|vgl|evtl)\.\Z")


def _sentences(text: str, language: str) -> list[str]:
    sentences: list[str] = []
    for part in _SENTENCE.split(text):
        if language == "de" and sentences and _GERMAN_NO_BREAK.search(sentences[-1]):
            sentences[-1] += " " + part
        else:
            sentences.append(part)
    return sentences


def split_text(text: str, max_chars: int = MAX_CHARS, language: str = "") -> list[str]:
    """Parçaların kelimeleri birleştirildiğinde text.split() ile aynıdır.

    Önce cümle, sığmazsa yan cümle, o da sığmazsa kelime sınırından böler.
    max_chars'tan uzun tek kelime bölünmez, kendi parçası olur.
    """
    pieces: list[str] = []
    for sentence in _sentences(" ".join(text.split()), language):
        if len(sentence) <= max_chars:
            pieces.append(sentence)
            continue
        for clause in _CLAUSE.split(sentence):
            if len(clause) <= max_chars:
                pieces.append(clause)
            else:
                pieces.extend(clause.split(" "))

    chunks: list[str] = []
    for piece in filter(None, pieces):
        if chunks and len(chunks[-1]) + 1 + len(piece) <= max_chars:
            chunks[-1] += " " + piece
        else:
            chunks.append(piece)
    return chunks
