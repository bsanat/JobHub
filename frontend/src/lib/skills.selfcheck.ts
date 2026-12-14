// Run with: npx tsx src/lib/skills.selfcheck.ts
import assert from "node:assert/strict";
import { extractSkills, matchSkills } from "./skills";

assert.deepEqual(extractSkills("Нужен Java-разработчик: Spring, Kafka, SQL. JavaScript не нужен"), ["Java", "JavaScript", "Spring", "SQL", "Kafka"]);
assert.deepEqual(extractSkills("Опыт с 1С и Excel, водительские права категории B"), ["Excel", "1С", "Водительские права"]);
assert.deepEqual(matchSkills(["Java", "SQL", "Kafka"], ["java", "PostgreSQL", "sql"]), { matched: ["Java", "SQL"], missing: ["Kafka"] });
console.log("skills ok");
