export default async function main(args) {
  const { email } = args.inputVars;
  return { outputVars: { found: "yes" }, next: { path: "success" } };
}
