export type Component = { id: string; name: string; icon?: string; description?: string }
export type Message = { from: string; to: string; label: string; description?: string }
export type Decision = { decision: string; yes: Message[]; no: Message[] }
export type Workflow = { id: string; name: string; steps: (Message | Decision)[] }
export type Diagram = { title: string; source?: string; nodes: Component[]; workflows?: Workflow[] }

export function participants(flow: Workflow) {
  const calls = flow.steps.flatMap(step => 'decision' in step ? [...step.yes, ...step.no] : [step])
  return [...new Set(calls.flatMap(message => [message.from, message.to]))]
}
