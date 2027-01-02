# Mermaid diagrams

Write the diagram in a fenced block with the language `mermaid`. The note draws it in place of the source. To change it, move the cursor into the block, or click or tap the diagram.

## Flowchart

`TD` is top to bottom, `LR` is left to right. Write `<br>` for a line break in a label.

```mermaid
flowchart TD
  A[Order] --> B{Paid?}
  B -->|Yes| C[Ship<br>today]
  B -->|No| D((Wait))
  subgraph Warehouse
    C
  end
```

## Sequence diagram

```mermaid
sequenceDiagram
  participant A as Client
  participant B as Server
  A->>B: Request
  B-->>A: Answer
  Note over A,B: Done
```

## Class diagram

```mermaid
classDiagram
  Animal <|-- Bird
  Animal : +String name
  Bird : +fly()
```

## State diagram

```mermaid
stateDiagram-v2
  [*] --> Draft
  Draft --> Published: publish
  Published --> [*]
```

## Entity relationship diagram

```mermaid
erDiagram
  AUTHOR ||--o{ BOOK : writes
  BOOK {
    string title
    int year
  }
```

## Gantt chart

```mermaid
gantt
  title Plan
  dateFormat YYYY-MM-DD
  section Work
  Draft :a1, 2027-01-04, 3d
  Review :after a1, 2d
```

## Pie chart

```mermaid
pie title Time
  "Reading" : 40
  "Writing" : 60
```

## Limits

- Only a fenced block marked `mermaid` is drawn.
- When the diagram has an error, the note shows its source and the error message.
- A `click` statement that calls a JavaScript function does not work.
