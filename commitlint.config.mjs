export default {
  extends: ['@commitlint/config-conventional'],
  // Dependabot's commit bodies quote release notes with long lines.
  ignores: [(message) => /^Signed-off-by: dependabot\[bot\]/m.test(message)],
};
