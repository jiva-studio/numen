/** The fields of a node of unbash, with those it parses on first read (getters of its class). */
function readFields(node) {
  const fields = new Set(Object.keys(node));
  for (let proto = Object.getPrototypeOf(node); proto && proto !== Object.prototype; proto = Object.getPrototypeOf(proto)) {
    for (const [key, descriptor] of Object.entries(Object.getOwnPropertyDescriptors(proto))) if (descriptor.get) fields.add(key);
  }
  fields.delete("errors");
  return fields;
}

/** Calls visit on every node of a syntax tree of unbash, depth first. */
function visitNodes(node, visit) {
  if (Array.isArray(node)) {
    for (const one of node) visitNodes(one, visit);
    return;
  }
  if (!node || typeof node !== "object") return;
  if (typeof node.type === "string") visit(node);
  for (const field of readFields(node)) visitNodes(node[field], visit);
}

/** The nodes of a type in a syntax tree of unbash, depth first. */
export function listNodes(node, type) {
  const found = [];
  visitNodes(node, (one) => one.type === type && found.push(one));
  return found;
}
