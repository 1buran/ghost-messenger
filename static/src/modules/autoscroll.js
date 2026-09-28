export default (el) => {
  const scroll = () => {
    requestAnimationFrame(() => {
      el.scrollTo({
        top: el.scrollHeight,
        behavior: "smooth",
      });
    });
  };

  // 1. Follow the new messages
  const mutation = new MutationObserver(scroll);
  mutation.observe(el, { childList: true, subtree: true });

  // 2. Follow the appearing/disappearing on screen (section switch)
  const intersection = new IntersectionObserver(
    (entries) => {
      entries.forEach((entry) => {
        if (entry.isIntersecting) {
          // If element became visible, scroll it down
          scroll();
        }
      });
    },
    { threshold: 0.1 },
  ); // trigger on 10% of element visibility

  intersection.observe(el);

  // clean up
  return () => {
    mutation.disconnect();
    intersection.disconnect();
  };
};
