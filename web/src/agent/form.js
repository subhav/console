/**
 * What an agent asks of the user as a form (ACP's elicitation, whose schema is
 * a part of JSON Schema): questions with answers to choose from, mostly.
 *
 * @typedef {{value: string, title: string, about?: string}} Choice
 * @typedef {object} Field
 * @property {string} key
 * @property {string} title
 * @property {string} [about]
 * @property {"one" | "some" | "text" | "number" | "yes"} is what it takes: one choice, some of them, …
 * @property {Choice[]} choices
 * @property {boolean} required
 * @property {any} [usual]
 *
 * @typedef {{message: string, fields: Field[]}} Form
 * @typedef {Record<string, string | number | boolean | string[]>} Answers by the fields' keys
 */

/** @param {any} schema of one choice, or of an item of several @returns {Choice[] | null} */
function choicesOf({oneOf, anyOf, enum: values, enumNames} = {}) {
    const all = oneOf ?? anyOf;
    if (all) return all.map((/** @type {any} */ c) => ({value: c.const, title: c.title ?? c.const, about: c.description}));
    return values?.map((/** @type {string} */ value, /** @type {number} */ i) => ({value, title: enumNames?.[i] ?? value})) ?? null;
}

/** @param {{message: string, requestedSchema?: any}} asked @returns {Form} */
export function formOf({message, requestedSchema = {}}) {
    const {properties = {}, required = []} = requestedSchema;
    return {message, fields: Object.entries(properties).map(([key, p]) => {
        const some = p.type === "array", choices = choicesOf(some ? p.items : p);
        return {
            key, title: p.title ?? key, about: p.description, choices: choices ?? [], required: required.includes(key), usual: p.default,
            is: choices ? some ? "some" : "one" : p.type === "boolean" ? "yes" : p.type === "number" || p.type === "integer" ? "number" : "text",
        };
    })};
}

/**
 * If all it asks is one choice, which a click can answer; and the field for
 * other words, if it has one.
 * @param {Form} form
 */
export function choiceOf({fields}) {
    const [choice, ...more] = fields.toSorted((a, b) => Number(b.is === "one") - Number(a.is === "one"));
    return choice?.is === "one" && more.length < 2 && more.every((f) => f.is === "text" && !f.required) ? {choice, words: more.at(0)} : null;
}

/** What was filled in: nothing of what was left empty. @param {Form} form @param {FormData} data @returns {Answers} */
export function answersOf({fields}, data) {
    /** @type {Answers} */
    const answers = {};
    for (const {key, is} of fields) {
        const all = data.getAll(key).map(String).filter((v) => v.trim());
        if (is === "yes") answers[key] = all.length > 0;
        else if (all.length) answers[key] = is === "some" ? all : is === "number" ? Number(all[0]) : all[0];
    }
    return answers;
}
