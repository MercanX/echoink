"""Uzun metni sırayı ve kelimeleri koruyarak motorun kaldırabileceği parçalara böler."""

import re

# Chatterbox parça başına en çok 1000 konuşma jetonu (yaklaşık 40 sn) üretir;
# 250 karakter bunun altında kalır.
MAX_CHARS = 250

# Noktalama yalnız ardından boşluk geliyorsa sınırdır: "29.10.2026" ve "3,5" bölünmez.
_SENTENCE = re.compile(r"(?<=[.!?…])\s+")
_CLAUSE = re.compile(r"(?<=[,;:])\s+")


def split_text(text: str, max_chars: int = MAX_CHARS) -> list[str]:
    """Parçaların kelimeleri birleştirildiğinde text.split() ile aynıdır.

    Önce cümle, sığmazsa yan cümle, o da sığmazsa kelime sınırından böler.
    max_chars'tan uzun tek kelime bölünmez, kendi parçası olur.
    """
    pieces: list[str] = []
    for sentence in _SENTENCE.split(" ".join(text.split())):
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
