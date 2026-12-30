import asyncio
import unittest
from unittest.mock import AsyncMock
from app import checkout, after

class Paths(unittest.IsolatedAsyncioTestCase):
    async def test_rejection(self):
        engine = AsyncMock()
        self.assertEqual(await checkout(None, lambda _: False, engine), 401)
        engine.start.assert_not_awaited()

    async def test_hit(self):
        cache, db = AsyncMock(), AsyncMock()
        cache.get.return_value = 0
        self.assertEqual(await after(cache, db, 1), 0)
        db.read.assert_not_awaited()
