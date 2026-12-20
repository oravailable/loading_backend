// Only synchronize the two native range handles and numerical inputs.
// Filtering itself is a GET request handled by the server.
const form = document.querySelector('.containerships-filter');
if (form) {
    const ranges = [...form.querySelectorAll('input[type=range]')];
    for (const range of ranges) {
        const number = form.elements[range.dataset.bound];
        range.addEventListener('input', () => {
            number.value = range.value;
            const lower = form.elements.minCapacity;
            const upper = form.elements.maxCapacity;
            if (+lower.value > +upper.value) {
                const other = range.dataset.bound === 'minCapacity' ? upper : lower;
                other.value = range.value;
                ranges.find(r => r !== range).value = range.value;
            }
        });
        number.addEventListener('input', () => { range.value = number.value; });
    }
}
