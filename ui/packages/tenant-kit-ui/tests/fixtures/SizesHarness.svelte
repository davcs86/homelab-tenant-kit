<script lang="ts">
	import { Badge, Button, Card } from '../../src/lib/index.js';
</script>

<Button>Default</Button>
<Button size="sm">Small</Button>
<Button size="lg">Large</Button>
<Button size="xl">Extra large</Button>
<Button size="icon" aria-label="Edit">E</Button>
<Button variant="toast">Undo</Button>
<Button variant="secondary">Secondary</Button>
<Button variant="outline">Outline</Button>
<Button variant="ghost">Ghost</Button>
<Button variant="destructive">Delete</Button>
<Button variant="link">Link</Button>
<Badge>Badge</Badge>
<Card.Root data-testid="section">Section</Card.Root>
<Card.Root tier="summary" data-testid="summary">Summary</Card.Root>
<Card.Root tier="item" data-testid="item">Item</Card.Root>
