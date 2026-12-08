interface WorldName { name: string }

/** Use only worlds present in the current profile, keeping names case-sensitive. */
export function selectWorld(
  worlds: WorldName[] | undefined,
  selected: string | undefined,
  lastWorld: string | undefined,
): string {
  if (!worlds?.length) return "";
  if (selected && worlds.some((world) => world.name === selected)) return selected;
  if (lastWorld && worlds.some((world) => world.name === lastWorld)) return lastWorld;
  return worlds[0].name;
}
