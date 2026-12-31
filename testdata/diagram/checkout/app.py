import asyncio

async def buyer(keycloak, gateway):
    token = await keycloak.token()
    return await gateway.post('/checkouts', token)

async def checkout(token, valid, temporal):
    if not valid(token):
        return 401
    return await temporal.start('purchase')

async def purchase(payment, stock, nats):
    await asyncio.gather(payment.charge(), stock.reserve())
    await nats.publish('Purchased')

async def charge(simulator, postgres):
    result = await simulator.authorize()
    await postgres.save(result)
    return result

async def before(db, key):
    return await db.read(key)

async def after(cache, db, key):
    hit = await cache.get(key)
    if hit is not None:
        return hit
    value = await db.read(key)
    await cache.put(key, value)
    return value
