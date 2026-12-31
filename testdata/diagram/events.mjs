export async function receive(queue, journal, notify) {
  while (true) {
    const message = await queue.next()
    switch (message.kind) {
      case 'stop': return
      case 'order':
        if (await journal.seen(message.id)) continue
        await journal.save(message)
        break
      case 'refund':
        await journal.reverse(message)
        break
      default: throw Error('Unsupported event')
    }
    await notify.publish('Recorded')
    return
  }
}
