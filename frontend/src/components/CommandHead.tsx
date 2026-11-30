interface CommandHeadProps {
  id: string;
  text: string;
}

// A section heading in the look of a shell prompt: the prompt sign, the words and a
// dashed rule to the edge. Only the words are read out.
export function CommandHead({ id, text }: CommandHeadProps) {
  return (
    <h3 className="cmd-head" id={id}>
      <span className="sigil" aria-hidden="true">
        $
      </span>
      <span className="cmd">{text}</span>
      <span className="rule" aria-hidden="true" />
    </h3>
  );
}
