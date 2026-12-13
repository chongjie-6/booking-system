import { createServer } from 'node:http'
import type { BrowserContext } from '@playwright/test'
import { STRIPE } from './settings.ts'

type Intent = { id: string; amount: number; status: string; client_secret: string; metadata: Record<string, string>; latest_charge?: { amount_refunded: number } }

// Stands in for Stripe: its API for the backend, and its card form for the browser, where paying always works.
export class FakeStripe {
  intents = new Map<string, Intent>()

  private server = createServer(async (req, res) => {
    let body = ''
    for await (const chunk of req) body += chunk
    const form = new URLSearchParams(body)
    const answer = (status: number, json: unknown) => res.writeHead(status, { 'Content-Type': 'application/json' }).end(JSON.stringify(json))
    if (req.method === 'POST' && req.url === '/payment_intents') {
      const id = `pi_${this.intents.size + 1}`
      const metadata = Object.fromEntries([...form].flatMap(([k, v]) => (k.startsWith('metadata[') ? [[k.slice(9, -1), v]] : [])))
      const intent = { id, amount: Number(form.get('amount')), status: 'requires_payment_method', client_secret: id, metadata }
      this.intents.set(id, intent)
      return answer(200, intent)
    }
    const intent = this.intents.get(form.get('payment_intent') ?? req.url!.split(/[/?]/)[2])
    if (!intent) return answer(404, { error: { code: 'resource_missing' } })
    if (req.url === '/refunds') intent.latest_charge = { amount_refunded: intent.amount }
    answer(200, intent)
  })

  start = () => new Promise<void>((done) => this.server.listen(Number(new URL(STRIPE).port), done))
  stop = () => this.server.close()

  async fakeCardForm(context: BrowserContext) {
    await context.exposeFunction('payFake', (id: string) => {
      this.intents.get(id)!.status = 'succeeded'
    })
    await context.route('https://js.stripe.com/**', (route) =>
      route.fulfill({
        contentType: 'text/javascript',
        body: `window.Stripe = () => ({
          elements: ({ clientSecret }) => ({
            clientSecret,
            create: () => ({ mount: (el) => { el.textContent = 'Card form' }, destroy() {} }),
          }),
          confirmPayment: async ({ elements }) => {
            await window.payFake(elements.clientSecret)
            return { paymentIntent: { id: elements.clientSecret } }
          },
        })`,
      }),
    )
  }
}
