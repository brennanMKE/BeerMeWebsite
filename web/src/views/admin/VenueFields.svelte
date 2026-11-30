<!-- A venue's own fields: for a new venue in the event form, and for fixing an existing one. -->
<script lang="ts">
  import type { Errors, Field, NewVenue } from '../../lib/adminApi';

  let {
    venue = $bindable(),
    errors,
    prefix,
    ontouch,
    onenter,
  }: {
    venue: NewVenue;
    errors: Errors; // only the messages to show now
    prefix: string; // makes the input ids unique
    ontouch?: (field: Field) => void;
    onenter?: () => void; // Enter in a field; without it Enter submits the form around
  } = $props();

  function keydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && onenter) {
      e.preventDefault();
      onenter();
    }
  }
</script>

<div class="field">
  <label for="{prefix}-name">Name</label>
  <input
    id="{prefix}-name"
    bind:value={venue.name}
    autocomplete="off"
    aria-required="true"
    aria-invalid={errors['venue.name'] ? 'true' : undefined}
    aria-describedby="{prefix}-name-msg"
    onblur={() => ontouch?.('venue.name')}
    onkeydown={keydown}
  />
  <p id="{prefix}-name-msg" class="msg" class:error={!!errors['venue.name']}>{errors['venue.name'] ?? ''}</p>
</div>
<div class="field">
  <label for="{prefix}-address">Address</label>
  <input
    id="{prefix}-address"
    bind:value={venue.address}
    autocomplete="off"
    placeholder="Street, city, state and ZIP"
    aria-describedby="{prefix}-address-msg"
    onkeydown={keydown}
  />
  <p id="{prefix}-address-msg" class="msg">Shown on the site and used for the map link and calendar location.</p>
</div>
<div class="field">
  <label for="{prefix}-yelp">Yelp link</label>
  <input
    id="{prefix}-yelp"
    type="url"
    bind:value={venue.yelp}
    placeholder="https://www.yelp.com/biz/…"
    aria-invalid={errors['venue.yelp'] ? 'true' : undefined}
    aria-describedby="{prefix}-yelp-msg"
    onblur={() => ontouch?.('venue.yelp')}
    onkeydown={keydown}
  />
  <p id="{prefix}-yelp-msg" class="msg" class:error={!!errors['venue.yelp']}>{errors['venue.yelp'] ?? ''}</p>
</div>
<div class="field">
  <label for="{prefix}-map">Map link</label>
  <input
    id="{prefix}-map"
    type="url"
    bind:value={venue.map}
    placeholder="https://maps.apple.com/…"
    aria-invalid={errors['venue.map'] ? 'true' : undefined}
    aria-describedby="{prefix}-map-msg"
    onblur={() => ontouch?.('venue.map')}
    onkeydown={keydown}
  />
  <p id="{prefix}-map-msg" class="msg" class:error={!!errors['venue.map']}>
    {errors['venue.map'] ?? 'Optional. Without one, the map link searches for the address.'}
  </p>
</div>
